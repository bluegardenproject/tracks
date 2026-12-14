package side

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/track"
)

func TestSettled(t *testing.T) {
	ended := track.State{ClosedAt: time.UnixMilli(1)}
	pr := func(n int, s track.PRState) track.PR { return track.PR{Number: n, State: s} }
	for _, tc := range []struct {
		name string
		t    track.Track
		want bool
	}{
		{"running", track.Track{}, false},
		{"running, its PR merged", track.Track{PRs: []track.PR{pr(1, track.PRMerged)}}, false},
		{"ended without a PR", track.Track{State: ended}, true},
		{"ended, its PR open", track.Track{State: ended, PRs: []track.PR{pr(1, track.PROpen)}}, false},
		{"ended, its PR a draft", track.Track{State: ended, PRs: []track.PR{pr(1, track.PRDraft)}}, false},
		{"ended, its PRs merged and closed", track.Track{State: ended, PRs: []track.PR{pr(1, track.PRMerged), pr(2, track.PRClosed)}}, true},
	} {
		if got := Settled(tc.t); got != tc.want {
			t.Errorf("%s: settled %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestOnMerge(t *testing.T) {
	ended := track.State{ClosedAt: time.UnixMilli(1)}
	pr := func(n int, s track.PRState) track.PR {
		return track.PR{Number: n, State: s, URL: fmt.Sprintf("https://github.com/acme/api/pull/%d", n)}
	}
	st := func(state track.State, prs ...track.PR) track.Track {
		return track.Track{Parent: "main", Side: "side-000123", State: state, PRs: prs}
	}
	clean := Merge{URL: "https://github.com/acme/api/pull/1", Number: 1, Base: "main", Default: "main", Read: true}
	with := func(m Merge, f func(*Merge)) Merge { f(&m); return m }
	for _, tc := range []struct {
		name string
		t    track.Track
		m    Merge
		want Verdict
	}{
		{"its one PR, read before it merged", st(track.State{}, pr(1, track.PROpen)), clean, Verdict{End: true}},
		{"its PR merged, the others settled", st(track.State{}, pr(1, track.PRMerged), pr(2, track.PRClosed), pr(3, track.PRMerged)), clean, Verdict{End: true}},
		{"another PR open", st(track.State{}, pr(1, track.PRMerged), pr(2, track.PROpen)), clean, Verdict{Why: "its PR #2 is still open"}},
		{"two more, one a draft", st(track.State{}, pr(1, track.PRMerged), pr(2, track.PRDraft), pr(3, track.PROpen)), clean,
			Verdict{Why: "its PRs #2, #3 are still open"}},
		{"ended already", st(ended, pr(1, track.PRMerged)), clean, Verdict{}},
		{"ended, another PR open", st(ended, pr(1, track.PRMerged), pr(2, track.PROpen)), clean, Verdict{}},
		{"not a side track", track.Track{PRs: []track.PR{pr(1, track.PRMerged)}}, clean, Verdict{}},
		{"threads still open", st(track.State{}, pr(1, track.PRMerged)), with(clean, func(m *Merge) { m.Waiting = 5 }),
			Verdict{Hold: true, Why: "5 review threads or comments still wait for an answer on #1"}},
		{"one thread", st(track.State{}, pr(1, track.PRMerged)), with(clean, func(m *Merge) { m.Waiting = 1 }),
			Verdict{Hold: true, Why: "1 review thread or comment still waits for an answer on #1"}},
		{"threads not read", st(track.State{}, pr(1, track.PRMerged)), with(clean, func(m *Merge) { m.Waiting, m.Read = 5, false }),
			Verdict{End: true}},
		{"threads and another PR open", st(track.State{}, pr(1, track.PRMerged), pr(2, track.PROpen)), with(clean, func(m *Merge) { m.Waiting = 2 }),
			Verdict{Hold: true, Why: "its PR #2 is still open; 2 review threads or comments still wait for an answer on #1"}},
		{"no thread here, another merged PR held", st(track.State{}, pr(1, track.PRMerged), pr(2, track.PRMerged)),
			with(clean, func(m *Merge) { m.Number, m.URL, m.Held = 2, pr(2, track.PRMerged).URL, []int{1} }),
			Verdict{Hold: true, Why: "comments are still open on #1"}},
		{"merged into a branch that landed already", st(track.State{}, pr(1, track.PRMerged)),
			with(clean, func(m *Merge) { m.Base, m.BaseLanded = "feat/x", true }),
			Verdict{Body: "#1 merged into `feat/x`, which had already merged into main: its changes are not on main and need a re-land."}},
		{"merged into a branch that landed, threads open too", st(track.State{}, pr(1, track.PRMerged)),
			with(clean, func(m *Merge) { m.Base, m.BaseLanded, m.Waiting = "feat/x", true, 3 }),
			Verdict{Body: "#1 merged into `feat/x`, which had already merged into main: its changes are not on main and need a re-land."}},
		{"merged into a branch still on its way", st(track.State{}, pr(1, track.PRMerged)),
			with(clean, func(m *Merge) { m.Base = "feat/x" }), Verdict{End: true}},
		{"base landed, default branch unknown", st(track.State{}, pr(1, track.PRMerged)),
			with(clean, func(m *Merge) { m.Base, m.BaseLanded, m.Default = "feat/x", true, "" }), Verdict{End: true}},
	} {
		if got := OnMerge(tc.t, tc.m); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %+v; want %+v", tc.name, got, tc.want)
		}
	}
}

func TestOnHeld(t *testing.T) {
	ended := track.State{ClosedAt: time.UnixMilli(1)}
	pr := func(n int, s track.PRState) track.PR { return track.PR{Number: n, State: s} }
	st := func(state track.State, prs ...track.PR) track.Track {
		return track.Track{Parent: "main", Side: "side-000123", State: state, PRs: prs}
	}
	merged := st(track.State{}, pr(1, track.PRMerged))
	for _, tc := range []struct {
		name string
		t    track.Track
		held []Held
		end  bool
		why  string
	}{
		{"answered", merged, []Held{{1, 0, true}}, true, ""},
		{"still waiting", merged, []Held{{1, 2, true}}, false, "2 review threads or comments still wait for an answer on #1"},
		{"not read", merged, []Held{{1, 0, false}}, false, "comments may still be open on #1"},
		{"one waiting, one not read", st(track.State{}, pr(1, track.PRMerged), pr(2, track.PRMerged)), []Held{{1, 2, true}, {2, 0, false}}, false,
			"2 review threads or comments still wait for an answer on #1; comments may still be open on #2"},
		{"one of two answered", st(track.State{}, pr(1, track.PRMerged), pr(2, track.PRMerged)), []Held{{1, 0, true}, {2, 1, true}}, false,
			"1 review thread or comment still waits for an answer on #2"},
		{"answered, another PR open", st(track.State{}, pr(1, track.PRMerged), pr(2, track.PROpen)), []Held{{1, 0, true}}, false,
			"its PR #2 is still open"},
		{"ended meanwhile", st(ended, pr(1, track.PRMerged)), []Held{{1, 0, true}}, false, ""},
		{"not a side track", track.Track{PRs: []track.PR{pr(1, track.PRMerged)}}, []Held{{1, 0, true}}, false, ""},
	} {
		if end, why := OnHeld(tc.t, tc.held); end != tc.end || why != tc.why {
			t.Errorf("%s: end %v, %q; want %v, %q", tc.name, end, why, tc.end, tc.why)
		}
	}
}

func TestHasPR(t *testing.T) {
	sides := []track.Track{
		{PRs: []track.PR{{URL: "https://github.com/acme/api/pull/1"}}},
		{PRs: []track.PR{{URL: "https://github.com/acme/api/pull/2"}, {URL: "https://github.com/acme/web/pull/3"}}},
	}
	for url, want := range map[string]bool{
		"https://github.com/acme/api/pull/1": true,
		"https://github.com/acme/web/pull/3": true,
		"https://github.com/acme/web/pull/1": false,
	} {
		if got := HasPR(sides, url); got != want {
			t.Errorf("%s: %v, want %v", url, got, want)
		}
	}
	if HasPR(nil, "https://github.com/acme/api/pull/1") {
		t.Error("no side tracks have a PR")
	}
}

func TestWaits(t *testing.T) {
	ended := track.State{ClosedAt: time.UnixMilli(1)}
	sides := []track.Track{
		{Name: "relay-store"},
		{Name: "relay-cli", State: ended, PRs: []track.PR{{Number: 231, State: track.PROpen}, {Number: 232, State: track.PRDraft}}},
		{Name: "docs", State: ended},
		{Name: "ui", PRs: []track.PR{{Number: 7, State: track.PROpen}}},
	}
	got := Waits("api-cache", "it ends", Left(sides))
	want := "api-cache waits for its side tracks before it ends: relay-store (running), relay-cli (PRs #231, #232 open), " +
		"ui (running, PR #7 open). End each, and merge or close its pull request."
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	if got := Waits("api-cache", "it ends", Left(sides[2:3])); got != "" {
		t.Errorf("settled side tracks: %q, want nothing", got)
	}
}

func TestIs(t *testing.T) {
	if Is(track.Track{Parent: "a"}) || Is(track.Track{Side: "side-000001"}) || !Is(track.Track{Parent: "a", Side: "side-000001"}) {
		t.Error("a side track is one with a handle on the relay of a main track that's still there")
	}
}

func TestNotices(t *testing.T) {
	st := track.Track{Name: "relay-store", Side: "side-000123", Prompt: "  Store the relay\nin SQLite"}
	if got := Joined(st); got != "@side-000123 joined: side track relay-store, Store the relay" {
		t.Errorf("joined %q", got)
	}
	if got := LeftNotice(st, "it ended"); got != "@side-000123 left: it ended." {
		t.Errorf("left %q", got)
	}
}

func TestAttachedPRsDoNotBlockSettling(t *testing.T) {
	ended := track.State{ClosedAt: time.UnixMilli(1)}
	attached := track.PR{URL: "https://github.com/acme/api/pull/99", Number: 99, State: track.PROpen, Role: track.PRAttached}
	own := track.PR{URL: "https://github.com/acme/api/pull/10", Number: 10, State: track.PRMerged}
	st := track.Track{Name: "watcher", Parent: "main", Side: "side-000001", State: ended, PRs: []track.PR{own, attached}}
	if !Settled(st) {
		t.Error("ended side track with only an attached open PR should be settled")
	}
	if HasPR([]track.Track{st}, attached.URL) {
		t.Error("HasPR should ignore attached PRs")
	}
	openSide := track.Track{Name: "watcher", Parent: "main", Side: "side-000001", PRs: []track.PR{own, attached}}
	if got := OnMerge(openSide, Merge{URL: own.URL, Number: own.Number}); got != (Verdict{End: true}) {
		t.Errorf("OnMerge with open attached PR = %+v; want it to end", got)
	}
}

func TestEndsOnDone(t *testing.T) {
	ended := track.State{ClosedAt: time.UnixMilli(1)}
	pr := track.PR{Number: 1, State: track.PRMerged}
	attached := track.PR{Number: 2, State: track.PROpen, Role: track.PRAttached}
	st := func(state track.State, prs ...track.PR) track.Track {
		return track.Track{Parent: "main", Side: "side-000123", State: state, PRs: prs}
	}
	for _, tc := range []struct {
		name    string
		t       track.Track
		outcome relay.Outcome
		waiting []int64
		want    bool
	}{
		{"an analysis reports done", st(track.State{}), relay.Done, nil, true},
		{"it only watches a PR", st(track.State{}, attached), relay.Done, nil, true},
		{"it owns a PR", st(track.State{}, pr), relay.Done, nil, false},
		{"it owns an open PR", st(track.State{}, track.PR{Number: 3, State: track.PROpen}), relay.Done, nil, false},
		{"the report passes", st(track.State{}), relay.Pass, nil, false},
		{"the report needs input", st(track.State{}), relay.NeedsInput, nil, false},
		{"the report has no outcome", st(track.State{}), "", nil, false},
		{"a question waits", st(track.State{}), relay.Done, []int64{7}, false},
		{"ended already", st(ended), relay.Done, nil, false},
		{"not a side track", track.Track{}, relay.Done, nil, false},
	} {
		if got := EndsOnDone(tc.t, tc.outcome, tc.waiting); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}
