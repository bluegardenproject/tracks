package team

import (
	"slices"
	"testing"
)

func TestReadyFollowsPlanOrderAndAcceptedNeeds(t *testing.T) {
	tm := newTeam()
	plan1(t, tm, brief("c"), brief("a"), brief("b", "a"), brief("d", "a", "c"))
	if got := Ready(tm); !slices.Equal(got, []string{"c", "a"}) {
		t.Fatalf("got %v", got)
	}
	for _, st := range []string{StateRunning, StateReported, StateFailed, StateCancelled} {
		find(tm, "a").State = st
		if slices.Contains(Ready(tm), "b") {
			t.Fatalf("b started while a is %s", st)
		}
	}
	find(tm, "a").State, find(tm, "a").Session = StateAccepted, ""
	find(tm, "c").State = StateAccepted
	if got := Ready(tm); !slices.Equal(got, []string{"b", "d"}) {
		t.Fatalf("got %v", got)
	}
}

func TestReadyCountsEverySessionAgainstTheLimit(t *testing.T) {
	for _, st := range []string{StateRunning, StateReported, StateAccepted, StateFailed, StateCancelled} {
		t.Run(st, func(t *testing.T) {
			tm := newTeam()
			plan1(t, tm, brief("h1"), brief("h2"), brief("h3"), brief("q1"), brief("q2"))
			for _, id := range []string{"h1", "h2", "h3"} {
				find(tm, id).State, find(tm, id).Session = st, "s-"+id
			}
			if got := Ready(tm); len(got) != 0 {
				t.Fatalf("limit reached, got %v", got)
			}
			release(tm, "h1")
			if got := Ready(tm); !slices.Equal(got, []string{"q1"}) {
				t.Fatalf("one slot free, got %v", got)
			}
			release(tm, "h2")
			release(tm, "h3")
			if got := Ready(tm); !slices.Equal(got, []string{"q1", "q2"}) {
				t.Fatalf("got %v", got)
			}
		})
	}
}

func TestReadyCapsAtFreeSlots(t *testing.T) {
	tm := newTeam()
	plan1(t, tm, brief("a"), brief("b"), brief("c"), brief("d"), brief("e"))
	if got := Ready(tm); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Fatalf("got %v", got)
	}
	start(t, tm, "a")
	if got := Ready(tm); !slices.Equal(got, []string{"b", "c"}) {
		t.Fatalf("got %v", got)
	}
}

func TestReadyEdges(t *testing.T) {
	if got := Ready(nil); got == nil || len(got) != 0 {
		t.Fatalf("nil team: %v", got)
	}
	tm := newTeam()
	plan1(t, tm, brief("a"), brief("b"))
	tm.Assignments[1].Session = "half-launched"
	if got := Ready(tm); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("a queued assignment that holds a session is not offered again: %v", got)
	}
	for _, limit := range []int{0, -1, 1} {
		tm.Limit = limit
		if got := Ready(tm); len(got) != 0 {
			t.Fatalf("limit %d with one held session: %v", limit, got)
		}
	}
	tm.Limit = 2
	tm.Assignments[0].Needs = []string{"ghost"}
	if got := Ready(tm); len(got) != 0 {
		t.Fatalf("an unknown need is never accepted: %v", got)
	}
}

func TestReadyIsDeterministicAndReadOnly(t *testing.T) {
	tm := newTeam()
	plan1(t, tm, brief("z"), brief("y"), brief("x"))
	before := snapshot(t, tm)
	first := Ready(tm)
	for range 20 {
		if got := Ready(tm); !slices.Equal(got, first) {
			t.Fatalf("%v != %v", got, first)
		}
	}
	first[0] = "tampered"
	if snapshot(t, tm) != before || Ready(tm)[0] != "z" {
		t.Fatal("Ready is not read-only")
	}
}
