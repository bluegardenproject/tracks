package tracks

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/internal/track"
)

// A merged PR's answer: PR 4, merged at 10:05 into base, with baseRef
// (`"baseRef":{"name":"feat/x"}` or null) in the repo whose default
// branch is main.
func mergedAnswer(base, baseRef string) string {
	return `{"data":{"viewer":{"login":"me"},"p0":{"pullRequest":{"url":"https://github.com/a/b/pull/4","state":"MERGED",
"isDraft":false,"mergeable":"UNKNOWN","baseRefName":"` + base + `","headRefOid":"aaa","headRefName":"feat/y","mergedAt":"2026-12-09T10:05:00Z",
"baseRef":` + baseRef + `,"commits":{"nodes":[]},"reviewThreads":{"nodes":[]},"talk":{"nodes":[]},"reviews":{"nodes":[]}},
"defaultBranchRef":{"name":"main"}}}}`
}

func TestGHPollReadsWhereAPRMerged(t *testing.T) {
	ctx := context.Background()
	four, _ := track.ParsePR("https://github.com/a/b/pull/4")
	const exists, gone = `{"name":"feat/x"}`, `null`
	for _, tc := range []struct {
		name, base, baseRef string
		// What the branch's merged PRs say, "" for no follow-up answer.
		landings string
		asks     int
		landed   bool
	}{
		{"into the default branch", "main", exists, "", 1, false},
		{"its base merged before", "feat/x", exists, `[{"state":"MERGED","mergedAt":"2026-12-09T10:01:00Z"}]`, 2, true},
		{"its base merged after: a fan-in", "feat/x", gone, `[{"state":"MERGED","mergedAt":"2026-12-09T10:09:00Z"}]`, 2, false},
		{"its base merged before and after: a long-lived branch", "develop", exists,
			`[{"state":"MERGED","mergedAt":"2026-12-09T10:09:00Z"},{"state":"MERGED","mergedAt":"2026-12-01T10:09:00Z"}]`, 2, false},
		{"its base has an open PR", "develop", exists,
			`[{"state":"OPEN","mergedAt":null},{"state":"MERGED","mergedAt":"2026-12-01T10:09:00Z"}]`, 2, false},
		{"its base is gone, no PR from it merged", "feat/x", gone, `[]`, 2, true},
		{"its base is on its way", "feat/x", exists, `[]`, 2, false},
	} {
		calls := filepath.Join(t.TempDir(), "calls")
		t.Setenv("CALLS", calls)
		gh := fakeGH(t, `echo x >> "$CALLS"
case "$*" in
*"l0: repository"*) echo '{"data":{"l0":{"pullRequests":{"nodes":`+tc.landings+`}}}}' ;;
*) echo '`+mergedAnswer(tc.base, tc.baseRef)+`' ;;
esac`)
		a, err := gh.Poll(ctx, Query{PRs: []track.PR{four}})
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		got := a.PRs[four.URL]
		if got.DefaultBranch != "main" || got.BaseLanded != tc.landed || got.MergedAt.IsZero() {
			t.Errorf("%s: default %q, landed %v, merged at %v; want main, %v", tc.name, got.DefaultBranch, got.BaseLanded, got.MergedAt, tc.landed)
		}
		if b, _ := os.ReadFile(calls); strings.Count(string(b), "x") != tc.asks {
			t.Errorf("%s: %d calls, want %d", tc.name, strings.Count(string(b), "x"), tc.asks)
		}
	}
}

func TestGHPollOpenPRsAskNothingMore(t *testing.T) {
	calls := filepath.Join(t.TempDir(), "calls")
	t.Setenv("CALLS", calls)
	gh := fakeGH(t, `echo x >> "$CALLS"; echo '`+strings.Replace(mergedAnswer("feat/x", `{"name":"feat/x"}`), `"state":"MERGED"`, `"state":"OPEN"`, 1)+`'`)
	four, _ := track.ParsePR("https://github.com/a/b/pull/4")
	a, err := gh.Poll(context.Background(), Query{PRs: []track.PR{four}})
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(calls); strings.Count(string(b), "x") != 1 || a.PRs[four.URL].BaseLanded {
		t.Errorf("%d calls, landed %v; want one call, not landed: only a merged PR's base matters", strings.Count(string(b), "x"), a.PRs[four.URL].BaseLanded)
	}
}

func TestLanded(t *testing.T) {
	at := func(d int) time.Time { return time.Date(2026, 12, d, 10, 0, 0, 0, time.UTC) }
	merged := func(d int) madeFrom { return madeFrom{"MERGED", at(d)} }
	for _, tc := range []struct {
		name string
		from []madeFrom
		want bool
	}{
		{"none", nil, false},
		{"merged before", []madeFrom{merged(1)}, true},
		{"merged after", []madeFrom{merged(9)}, false},
		{"before and after", []madeFrom{merged(9), merged(1)}, false},
		{"one open", []madeFrom{{"OPEN", time.Time{}}, merged(1)}, false},
		{"merged at no known time", []madeFrom{{"MERGED", time.Time{}}}, false},
	} {
		if got := landed(at(5), tc.from, false); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
	if landed(time.Time{}, []madeFrom{merged(1)}, false) {
		t.Error("landed with no time the PR merged at")
	}
}

func TestLandedForAGoneBranch(t *testing.T) {
	if !landed(time.Now(), nil, true) || landed(time.Now(), nil, false) {
		t.Error("a branch with no PR from it landed unless it's gone")
	}
	if landed(time.Now(), []madeFrom{{"OPEN", time.Time{}}}, true) {
		t.Error("a gone branch with an open PR from it landed")
	}
}

// A follow-up read that fails leaves a merge as it was: nothing says it
// went nowhere.
func TestGHPollKeepsAMergeWhenTheFollowUpFails(t *testing.T) {
	four, _ := track.ParsePR("https://github.com/a/b/pull/4")
	for name, script := range map[string]string{
		"gh fails":      `exit 1`,
		"an alias fail": `echo '{"data":{"l0":null},"errors":[{"path":["l0"],"message":"boom"}]}'`,
		"no alias":      `echo '{"data":{"l0":{"pullRequests":{"nodes":[]}}},"errors":[{"message":"boom"}]}'`,
	} {
		gh := fakeGH(t, `case "$*" in
*"l0: repository"*) `+script+` ;;
*) echo '`+mergedAnswer("feat/x", "null")+`' ;;
esac`)
		a, err := gh.Poll(context.Background(), Query{PRs: []track.PR{four}})
		if err == nil {
			t.Errorf("%s: no error for a read that failed", name)
		}
		if got := a.PRs[four.URL]; !got.BaseGone || got.BaseLanded {
			t.Errorf("%s: gone %v, landed %v; want gone, not landed", name, got.BaseGone, got.BaseLanded)
		}
	}
}
