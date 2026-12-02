package side

import (
	"fmt"
	"testing"
	"time"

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
	const merged = "https://github.com/acme/api/pull/1"
	st := func(state track.State, prs ...track.PR) track.Track {
		return track.Track{Parent: "main", Side: "side-000123", State: state, PRs: prs}
	}
	for _, tc := range []struct {
		name string
		t    track.Track
		end  bool
		why  string
	}{
		{"its one PR, read before it merged", st(track.State{}, pr(1, track.PROpen)), true, ""},
		{"its PR merged, the others settled", st(track.State{}, pr(1, track.PRMerged), pr(2, track.PRClosed), pr(3, track.PRMerged)), true, ""},
		{"another PR open", st(track.State{}, pr(1, track.PRMerged), pr(2, track.PROpen)), false, "its PR #2 is still open"},
		{"two more, one a draft", st(track.State{}, pr(1, track.PRMerged), pr(2, track.PRDraft), pr(3, track.PROpen)), false, "its PRs #2, #3 are still open"},
		{"ended already", st(ended, pr(1, track.PRMerged)), false, ""},
		{"ended, another PR open", st(ended, pr(1, track.PRMerged), pr(2, track.PROpen)), false, ""},
		{"not a side track", track.Track{PRs: []track.PR{pr(1, track.PRMerged)}}, false, ""},
	} {
		if end, why := OnMerge(tc.t, merged); end != tc.end || why != tc.why {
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
	if end, why := OnMerge(openSide, own.URL); !end || why != "" {
		t.Errorf("OnMerge with open attached PR = %v, %q; want true, empty", end, why)
	}
}
