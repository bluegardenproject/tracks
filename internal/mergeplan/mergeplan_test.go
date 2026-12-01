package mergeplan

import (
	"strings"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/internal/track"
)

func TestCheckProposer(t *testing.T) {
	ended := time.Unix(1, 0)
	cases := []struct {
		name string
		tr   track.Track
		want string
	}{
		{"work open", track.Track{Kind: track.Work}, ""},
		{"side track", track.Track{Kind: track.Work, Parent: "main", Side: "side-123456"}, "side track"},
		{"review track", track.Track{Kind: track.Review}, "review track"},
		{"plan track", track.Track{Kind: track.Plan}, "plan track"},
		{"ended work", track.Track{Kind: track.Work, State: track.State{ClosedAt: ended}}, "ended"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := CheckProposer(c.tr)
			if c.want == "" && err != nil {
				t.Fatalf("got %v, want nil", err)
			}
			if c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
				t.Fatalf("got %v, want %q", err, c.want)
			}
		})
	}
}

func TestParsePRs(t *testing.T) {
	cases := []struct {
		name string
		urls []string
		want int
		err  string
	}{
		{"empty", nil, 0, "at least one"},
		{"invalid", []string{"not-a-url"}, 0, "isn't a GitHub pull request"},
		{"duplicate", []string{
			"https://github.com/acme/api/pull/1",
			"https://github.com/acme/api/pull/1/files",
		}, 0, "listed twice"},
		{"valid two", []string{
			"https://github.com/acme/api/pull/1",
			"https://github.com/acme/api/pull/2",
		}, 2, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			prs, err := ParsePRs(c.urls)
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("got %v, want %q", err, c.err)
				}
				return
			}
			if err != nil || len(prs) != c.want {
				t.Fatalf("got %d, %v; want %d", len(prs), err, c.want)
			}
		})
	}
}

func TestPickMethod(t *testing.T) {
	cases := []struct {
		name            string
		allowed         AllowedMethods
		hasMergeCommits bool
		want            Method
		why             string
	}{
		{"prefers rebase", AllowedMethods{Rebase: true, Squash: true, Merge: true}, false, Rebase, ""},
		{"rebase blocked by merge commits falls back to squash", AllowedMethods{Rebase: true, Squash: true}, true, Squash, ""},
		{"rebase blocked by merge commits falls back to merge", AllowedMethods{Rebase: true, Merge: true}, true, Merge, ""},
		{"rebase only with merge commits", AllowedMethods{Rebase: true}, true, MethodNone, "merge commits"},
		{"none allowed", AllowedMethods{}, false, MethodNone, "no merge method"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, why := PickMethod(c.allowed, c.hasMergeCommits)
			if got != c.want {
				t.Errorf("method = %q, want %q", got, c.want)
			}
			if c.why != "" && !strings.Contains(why, c.why) {
				t.Errorf("why = %q, want %q", why, c.why)
			}
			if c.why == "" && why != "" {
				t.Errorf("why = %q, want empty", why)
			}
		})
	}
}

func TestStep(t *testing.T) {
	const u1 = "https://github.com/acme/api/pull/1"
	const u2 = "https://github.com/acme/api/pull/2"
	rebaseOnly := AllowedMethods{Rebase: true}
	cleanSnap := func(url, sha string) PRSnapshot {
		pr, _ := track.ParsePR(url)
		pr.State = track.PROpen
		pr.Health = track.Health{Base: "main", Head: sha, Mergeable: track.MergeClean, Checks: track.ChecksPassing}
		return PRSnapshot{PR: pr, Allowed: rebaseOnly}
	}

	cases := []struct {
		name   string
		plan   Plan
		snaps  map[string]PRSnapshot
		want   ActionKind
		index  int
		done   bool
		method Method
		reason string
	}{
		{
			name: "not approved does nothing",
			plan: Plan{State: Pending, Items: []Item{{URL: u1, SHA: "aaaaaaa", State: ItemWaiting}}},
			snaps: map[string]PRSnapshot{
				u1: cleanSnap(u1, "aaaaaaa"),
			},
			want: ActionNone,
		},
		{
			name:  "missing snapshot waits",
			plan:  Plan{State: Approved, Items: []Item{{URL: u1, SHA: "aaaaaaa", State: ItemWaiting}}},
			snaps: map[string]PRSnapshot{},
			want:  ActionNone,
		},
		{
			name: "ready PR merges",
			plan: Plan{State: Approved, Items: []Item{{URL: u1, SHA: "aaaaaaa", State: ItemWaiting}}},
			snaps: map[string]PRSnapshot{
				u1: cleanSnap(u1, "aaaaaaa"),
			},
			want:   ActionMerge,
			index:  0,
			method: Rebase,
		},
		{
			name: "merging PR still open waits for poll to see merged",
			plan: Plan{State: Approved, Items: []Item{
				{URL: u1, SHA: "aaaaaaa", State: ItemMerging},
				{URL: u2, SHA: "bbbbbbb", State: ItemWaiting},
			}},
			snaps: map[string]PRSnapshot{
				u1: cleanSnap(u1, "aaaaaaa"),
				u2: cleanSnap(u2, "bbbbbbb"),
			},
			want: ActionNone,
		},
		{
			name: "poll sees first PR merged",
			plan: Plan{State: Approved, Items: []Item{
				{URL: u1, SHA: "aaaaaaa", State: ItemMerging},
				{URL: u2, SHA: "bbbbbbb", State: ItemWaiting},
			}},
			snaps: map[string]PRSnapshot{
				u1: func() PRSnapshot { s := cleanSnap(u1, "aaaaaaa"); s.PR.State = track.PRMerged; return s }(),
				u2: cleanSnap(u2, "bbbbbbb"),
			},
			want:  ActionMarkMerged,
			index: 0,
			done:  false,
		},
		{
			name: "poll sees last PR merged finishes plan",
			plan: Plan{State: Approved, Items: []Item{
				{URL: u1, SHA: "aaaaaaa", State: ItemMerged},
				{URL: u2, SHA: "bbbbbbb", State: ItemMerging},
			}},
			snaps: map[string]PRSnapshot{
				u2: func() PRSnapshot { s := cleanSnap(u2, "bbbbbbb"); s.PR.State = track.PRMerged; return s }(),
			},
			want:  ActionMarkMerged,
			index: 1,
			done:  true,
		},
		{
			name: "head SHA changed pauses",
			plan: Plan{State: Approved, Items: []Item{{URL: u1, SHA: "aaaaaaa", State: ItemWaiting}}},
			snaps: map[string]PRSnapshot{
				u1: cleanSnap(u1, "ccccccc"),
			},
			want:   ActionPause,
			index:  0,
			reason: "aaaaaaa → ccccccc",
		},
		{
			name: "draft PR stops",
			plan: Plan{State: Approved, Items: []Item{{URL: u1, SHA: "aaaaaaa", State: ItemWaiting}}},
			snaps: map[string]PRSnapshot{
				u1: func() PRSnapshot { s := cleanSnap(u1, "aaaaaaa"); s.PR.State = track.PRDraft; return s }(),
			},
			want:   ActionStop,
			index:  0,
			reason: "draft",
		},
		{
			name: "closed PR stops",
			plan: Plan{State: Approved, Items: []Item{{URL: u1, SHA: "aaaaaaa", State: ItemWaiting}}},
			snaps: map[string]PRSnapshot{
				u1: func() PRSnapshot { s := cleanSnap(u1, "aaaaaaa"); s.PR.State = track.PRClosed; return s }(),
			},
			want:   ActionStop,
			index:  0,
			reason: "closed",
		},
		{
			name: "CI failing stops",
			plan: Plan{State: Approved, Items: []Item{{URL: u1, SHA: "aaaaaaa", State: ItemWaiting}}},
			snaps: map[string]PRSnapshot{
				u1: func() PRSnapshot {
					s := cleanSnap(u1, "aaaaaaa")
					s.PR.Health.Checks = track.ChecksFailing
					s.PR.Health.Failing = []string{"test"}
					return s
				}(),
			},
			want:   ActionStop,
			index:  0,
			reason: "CI failed: test",
		},
		{
			name: "conflicts stop",
			plan: Plan{State: Approved, Items: []Item{{URL: u1, SHA: "aaaaaaa", State: ItemWaiting}}},
			snaps: map[string]PRSnapshot{
				u1: func() PRSnapshot {
					s := cleanSnap(u1, "aaaaaaa")
					s.PR.Health.Mergeable = track.MergeConflicts
					return s
				}(),
			},
			want:   ActionStop,
			index:  0,
			reason: "conflicts with main",
		},
		{
			name: "merge commits on rebase-only repo stops",
			plan: Plan{State: Approved, Items: []Item{{URL: u1, SHA: "aaaaaaa", State: ItemWaiting}}},
			snaps: map[string]PRSnapshot{
				u1: func() PRSnapshot {
					s := cleanSnap(u1, "aaaaaaa")
					s.HasMergeCommits = true
					return s
				}(),
			},
			want:   ActionStop,
			index:  0,
			reason: "merge commits",
		},
		{
			name: "poll sees first PR merged when second is already merged finishes plan",
			plan: Plan{State: Approved, Items: []Item{
				{URL: u1, SHA: "aaaaaaa", State: ItemMerging},
				{URL: u2, SHA: "bbbbbbb", State: ItemMerged},
			}},
			snaps: map[string]PRSnapshot{
				u1: func() PRSnapshot { s := cleanSnap(u1, "aaaaaaa"); s.PR.State = track.PRMerged; return s }(),
			},
			want:  ActionMarkMerged,
			index: 0,
			done:  true,
		},
		{
			name: "stacked PR still targeting earlier PR head branch waits",
			plan: Plan{State: Approved, Items: []Item{
				{URL: u1, Repo: "acme/api", Number: 1, HeadBranch: "feat/one", SHA: "aaaaaaa", State: ItemMerged},
				{URL: u2, Repo: "acme/api", Number: 2, HeadBranch: "feat/two", SHA: "bbbbbbb", State: ItemWaiting},
			}},
			snaps: map[string]PRSnapshot{
				u2: func() PRSnapshot {
					s := cleanSnap(u2, "bbbbbbb")
					s.PR.Health.Base = "feat/one"
					return s
				}(),
			},
			want: ActionNone,
		},
		{
			name: "no CI checks stops",
			plan: Plan{State: Approved, Items: []Item{{URL: u1, SHA: "aaaaaaa", State: ItemWaiting}}},
			snaps: map[string]PRSnapshot{
				u1: func() PRSnapshot {
					s := cleanSnap(u1, "aaaaaaa")
					s.PR.Health.Checks = track.ChecksNone
					return s
				}(),
			},
			want:   ActionStop,
			index:  0,
			reason: "no CI checks reported: Tracks merges only green PRs",
		},
		{
			name: "CI pending waits",
			plan: Plan{State: Approved, Items: []Item{{URL: u1, SHA: "aaaaaaa", State: ItemWaiting}}},
			snaps: map[string]PRSnapshot{
				u1: func() PRSnapshot {
					s := cleanSnap(u1, "aaaaaaa")
					s.PR.Health.Checks = track.ChecksPending
					return s
				}(),
			},
			want: ActionNone,
		},
		{
			name: "mergeable unknown waits",
			plan: Plan{State: Approved, Items: []Item{{URL: u1, SHA: "aaaaaaa", State: ItemWaiting}}},
			snaps: map[string]PRSnapshot{
				u1: func() PRSnapshot {
					s := cleanSnap(u1, "aaaaaaa")
					s.PR.Health.Mergeable = track.MergeUnknown
					return s
				}(),
			},
			want: ActionNone,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Step(c.plan, c.snaps)
			if got.Kind != c.want {
				t.Fatalf("Kind = %v, want %v (action=%+v)", got.Kind, c.want, got)
			}
			if got.Index != c.index {
				t.Errorf("Index = %d, want %d", got.Index, c.index)
			}
			if got.Done != c.done {
				t.Errorf("Done = %v, want %v", got.Done, c.done)
			}
			if c.method != "" && got.Method != c.method {
				t.Errorf("Method = %q, want %q", got.Method, c.method)
			}
			if c.reason != "" && !strings.Contains(got.Reason, c.reason) {
				t.Errorf("Reason = %q, want %q", got.Reason, c.reason)
			}
		})
	}
}

func TestGateDecisionAndTable(t *testing.T) {
	u1 := "https://github.com/acme/api/pull/10"
	u2 := "https://github.com/acme/api/pull/11"
	pr1, _ := track.ParsePR(u1)
	pr1.State = track.PROpen
	pr1.Health = track.Health{Head: "1234567890", Mergeable: track.MergeClean, Checks: track.ChecksPassing}
	pr2, _ := track.ParsePR(u2)
	pr2.State = track.PROpen
	pr2.Health = track.Health{Head: "abcdef1234", Mergeable: track.MergeConflicts, Checks: track.ChecksFailing, Failing: []string{"lint"}}

	items := []Item{
		{Position: 0, URL: u1, Repo: "acme/api", Number: 10, SHA: "1234567890", State: ItemWaiting},
		{Position: 1, URL: u2, Repo: "acme/api", Number: 11, SHA: "abcdef1234", State: ItemWaiting},
	}
	snaps := map[string]PRSnapshot{
		u1: {PR: pr1, Allowed: AllowedMethods{Rebase: true}},
		u2: {PR: pr2, Allowed: AllowedMethods{Rebase: true}, HasMergeCommits: true},
	}
	req := GateDecision(3, items, snaps)
	if err := req.Check(); err != nil {
		t.Fatalf("GateDecision invalid: %v", err)
	}
	for _, want := range []string{"acme/api#10", "1234567", "can be merged by rebase", "acme/api#11", "abcdef1", "merge commits", "failing (lint)", "conflicts"} {
		if !strings.Contains(req.Body, want) {
			t.Errorf("body missing %q:\n%s", want, req.Body)
		}
	}
}
