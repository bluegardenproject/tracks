package tracks

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
		{"its base merged before", "feat/x", exists, `[{"mergedAt":"2026-12-09T10:01:00Z"}]`, 2, true},
		{"its base merged after: a fan-in", "feat/x", gone, `[{"mergedAt":"2026-12-09T10:09:00Z"}]`, 2, false},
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
