package side

import (
	"slices"
	"testing"

	"github.com/bluegardenproject/tracks/internal/relay"
)

func TestUnanswered(t *testing.T) {
	msgs := []relay.Message{
		{ID: 1, From: "side-1", To: "track", Kind: relay.Question},
		{ID: 2, From: "side-2", To: "track", Kind: relay.Question},
		{ID: 3, From: "track", To: "side-1", Kind: relay.Answer, ReplyTo: 1},
		{ID: 4, From: "side-1", To: "track", Kind: relay.Question},
		{ID: 5, From: "side-1", To: "side-2", Kind: relay.Question},          // not the main track's to answer
		{ID: 6, From: "track", To: "side-1", Kind: relay.Question},           // the main track's own
		{ID: 7, From: "side-3", To: "track", Kind: relay.Question},           // not among handles
		{ID: 8, From: "reviewer-1", To: "track", Kind: relay.Question},       // a train's
		{ID: 9, From: "side-2", To: "track", Kind: relay.Report, ReplyTo: 2}, // a report answers nothing
	}
	got := Unanswered(msgs, []string{"side-1", "side-2"})
	want := []Question{{2, "side-2"}, {4, "side-1"}}
	if !slices.Equal(got, want) {
		t.Errorf("Unanswered = %v, want %v", got, want)
	}
	if got := Unanswered(msgs, nil); got != nil {
		t.Errorf("Unanswered without side tracks = %v", got)
	}
	if got := Asked(want, "side-1"); !slices.Equal(got, []int64{4}) {
		t.Errorf("Asked = %v", got)
	}
}

func TestWaitsFor(t *testing.T) {
	for _, tc := range []struct {
		ids  []int64
		want string
	}{
		{nil, ""},
		{[]int64{371}, "your answer to #371"},
		{[]int64{371, 375}, "your answers to #371, #375"},
	} {
		if got := WaitsFor(tc.ids); got != tc.want {
			t.Errorf("WaitsFor(%v) = %q, want %q", tc.ids, got, tc.want)
		}
	}
}

func TestRestarted(t *testing.T) {
	const how = " tracks relay show <number> prints a question; answer it with " +
		"tracks relay send --to <handle> --kind answer --reply-to <number>."
	const decide = " The user's answer comes as a relay message from @user; tracks decide --withdraw <number> " +
		"takes back a decision that's settled meanwhile."
	for _, tc := range []struct {
		name string
		p    Pending
		want string // "" when nothing is sent
	}{
		{"nothing open", Pending{}, ""},
		{"one question", Pending{Questions: []Question{{371, "side-1"}}},
			"Tracks started again, and this is still open: @side-1 waits for your answer to #371." + how},
		{"side tracks in the order they asked", Pending{Questions: []Question{{371, "side-2"}, {372, "side-1"}, {380, "side-2"}}},
			"Tracks started again, and this is still open: @side-2 waits for your answers to #371, #380; " +
				"@side-1 waits for your answer to #372." + how},
		{"a decision", Pending{Decisions: []int64{3}},
			"Tracks started again, and this is still open: the user hasn't answered decision #3 yet, in the Relay Station." + decide},
		{"questions and decisions", Pending{Questions: []Question{{371, "side-1"}}, Decisions: []int64{3, 5}},
			"Tracks started again, and this is still open: @side-1 waits for your answer to #371; " +
				"the user hasn't answered decisions #3, #5 yet, in the Relay Station." + how + decide},
	} {
		got, ok := Restarted(tc.p)
		if ok != (tc.want != "") || got != tc.want {
			t.Errorf("%s: Restarted = %q, %v; want %q", tc.name, got, ok, tc.want)
		}
	}
}
