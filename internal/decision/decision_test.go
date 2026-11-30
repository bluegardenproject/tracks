package decision

import (
	"strings"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/track"
)

func TestCheckAsker(t *testing.T) {
	ended := track.State{ClosedAt: time.Now()}
	for _, tc := range []struct {
		name string
		t    track.Track
		want string // "" for allowed
	}{
		{"a plain Work track", track.Track{Kind: track.Work}, ""},
		{"a main track", track.Track{Kind: track.Work, ID: "main"}, ""},
		{"a side track", track.Track{Kind: track.Work, Parent: "main", Side: "side-1"}, "side track asks its main track"},
		{"a Review track", track.Track{Kind: track.Review}, "review track doesn't ask"},
		{"an Ask track", track.Track{Kind: track.Ask}, "ask track doesn't ask"},
		{"a Plan track", track.Track{Kind: track.Plan}, "plan track doesn't ask"},
		{"an ended Work track", track.Track{Kind: track.Work, State: ended}, "has ended"},
	} {
		err := CheckAsker(tc.t)
		if (err == nil) != (tc.want == "") || err != nil && !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", tc.name, err, tc.want)
		}
	}
}

func TestRequestCheck(t *testing.T) {
	for _, tc := range []struct {
		name string
		r    Request
		want string
	}{
		{"options", Request{Question: "Merge?", Options: []string{"Approve", "Deny"}}, ""},
		{"no options", Request{Question: "Which name?"}, ""},
		{"a body", Request{Question: "This wording?", Body: "**Relay.** …\n\nMore."}, ""},
		{"no question", Request{Question: "  "}, "has a question"},
		{"two lines", Request{Question: "Merge?\nNow?"}, "one line"},
		{"a long question", Request{Question: strings.Repeat("x", MaxQuestion+1)}, "put the rest in the body"},
		{"a control character", Request{Question: "Merge\x1b[2J?"}, "UTF-8 text"},
		{"a long body", Request{Question: "Q?", Body: strings.Repeat("x", relay.MaxBody+1)}, "the body is"},
		{"too many options", Request{Question: "Q?", Options: []string{"1", "2", "3", "4", "5", "6", "7"}}, "at most 6 options"},
		{"an empty option", Request{Question: "Q?", Options: []string{"Yes", " "}}, "an option is empty"},
		{"a twice option", Request{Question: "Q?", Options: []string{"Yes", " Yes"}}, "there twice"},
		{"a long option", Request{Question: "Q?", Options: []string{strings.Repeat("y", MaxOption+1)}}, "longer than"},
		{"a two-line option", Request{Question: "Q?", Options: []string{"Yes\nNo"}}, "one line"},
	} {
		err := tc.r.Check()
		if (err == nil) != (tc.want == "") || err != nil && !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", tc.name, err, tc.want)
		}
	}
	got := Request{Question: " Merge? ", Body: "Body.\n\n", Options: []string{" Yes", "No "}}.Clean()
	if got.Question != "Merge?" || got.Body != "Body." || got.Options[0] != "Yes" || got.Options[1] != "No" {
		t.Errorf("Clean = %+v", got)
	}
}

func TestCheckAnswer(t *testing.T) {
	open := Decision{ID: 3, State: Open, Options: []string{"Approve", "Deny"}}
	for _, tc := range []struct {
		name string
		d    Decision
		a    Answer
		want string
	}{
		{"an option", open, Answer{Option: "Approve"}, ""},
		{"words", open, Answer{Reply: "Only #283."}, ""},
		{"both", open, Answer{Option: "Deny", Reply: "Wait for CI."}, ""},
		{"nothing", open, Answer{Reply: "  "}, "chooses an option or says something"},
		{"another option", open, Answer{Option: "Maybe"}, "isn't one of"},
		{"answered already", Decision{ID: 3, State: Answered}, Answer{Reply: "x"}, "#3 is answered"},
		{"withdrawn", Decision{ID: 3, State: Withdrawn}, Answer{Reply: "x"}, "#3 is withdrawn"},
		{"too long", open, Answer{Reply: strings.Repeat("x", relay.MaxBody+1)}, "the reply is"},
	} {
		err := CheckAnswer(tc.d, tc.a)
		if (err == nil) != (tc.want == "") || err != nil && !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", tc.name, err, tc.want)
		}
	}
}

func TestCheckWithdraw(t *testing.T) {
	d := Decision{ID: 4, Asker: AgentAsker, State: Open}
	if err := CheckWithdraw(d, AgentAsker); err != nil {
		t.Errorf("its asker: %v", err)
	}
	if err := CheckWithdraw(Decision{ID: 4, Asker: TracksAsker, State: Open}, AgentAsker); err == nil {
		t.Error("the agent withdrew Tracks' decision")
	}
	if err := CheckWithdraw(Decision{ID: 4, Asker: AgentAsker, State: Answered}, AgentAsker); err == nil ||
		!strings.Contains(err.Error(), "already answered") {
		t.Errorf("an answered one: %v", err)
	}
}

func TestAnswerBody(t *testing.T) {
	d := Decision{ID: 7, Question: "Merge #283?", Options: []string{"Approve", "Deny"}}
	for _, tc := range []struct {
		a    Answer
		want string
	}{
		{Answer{Option: "Approve"}, "Decision #7: Merge #283?\nThe user chose: Approve"},
		{Answer{Reply: " Not yet. \n"}, "Decision #7: Merge #283?\nThe user said:\nNot yet."},
		{Answer{Option: "Deny", Reply: "CI first."}, "Decision #7: Merge #283?\nThe user chose: Deny\n\nAnd said:\nCI first."},
	} {
		if got := AnswerBody(d, tc.a); got != tc.want {
			t.Errorf("AnswerBody(%+v) = %q, want %q", tc.a, got, tc.want)
		}
	}
}

func TestReminderDue(t *testing.T) {
	at := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name string
		d    Decision
		now  time.Time
		want bool
	}{
		{"before the hour", Decision{State: Open, At: at}, at.Add(59 * time.Minute), false},
		{"at the hour", Decision{State: Open, At: at}, at.Add(time.Hour), true},
		{"reminded", Decision{State: Open, At: at, RemindedAt: at.Add(time.Hour)}, at.Add(3 * time.Hour), false},
		{"answered", Decision{State: Answered, At: at}, at.Add(2 * time.Hour), false},
	} {
		if got := ReminderDue(tc.d, tc.now); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestWaitingAndSummary(t *testing.T) {
	at := time.Date(2026, 11, 30, 10, 0, 0, 0, time.Local)
	ds := []Decision{
		{ID: 2, State: Open, At: at.Add(time.Minute), Question: "Second?"},
		{ID: 1, State: Answered, At: at, Question: "Done?"},
		{ID: 3, State: Open, At: at, Question: "First?"},
	}
	waiting := Waiting(ds)
	if len(waiting) != 2 || waiting[0].ID != 3 || waiting[1].ID != 2 {
		t.Fatalf("Waiting = %+v, want #3 then #2", waiting)
	}
	want := "Decisions waiting for the user, in the Relay Station:\n- #3, asked Nov 30 10:00: First?\n- #2, asked Nov 30 10:01: Second?"
	if got := Summary(waiting); got != want {
		t.Errorf("Summary = %q, want %q", got, want)
	}
	if Summary(nil) != "" {
		t.Error("no decisions should say nothing")
	}
}

func TestStatus(t *testing.T) {
	for n, want := range map[int]string{0: "", 1: "1 decision", 3: "3 decisions"} {
		if got := Status(n); got.Label != want || n > 0 && got.Badge != track.BadgeWarning {
			t.Errorf("Status(%d) = %+v, want %q", n, got, want)
		}
	}
}

func TestCheckCaller(t *testing.T) {
	const server, pane = 100, 200
	panes := map[int]bool{pane: true, 300: true}
	for _, tc := range []struct {
		name string
		c    Caller
		ok   bool
	}{
		{"a popup: under the server", Caller{Chain: []int{5000, 4999, server, 1}}, true},
		{"the popup itself", Caller{Chain: []int{5000, server}}, true},
		{"an agent's CLI call", Caller{Chain: []int{6000, 5999, pane, server, 1}}, false},
		{"the pane's process itself", Caller{Chain: []int{pane, server}}, false},
		{"a double fork, under launchd", Caller{Chain: []int{7000, 1}}, false},
		{"a chain that stops short", Caller{Chain: []int{7000, 6999}}, false},
		{"an agent's token", Caller{Token: "t", Chain: []int{5000, server}}, false},
		{"no process known", Caller{}, false},
	} {
		err := CheckCaller(tc.c, server, panes)
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v, want allowed %v", tc.name, err, tc.ok)
		}
	}
	if err := CheckCaller(Caller{Chain: []int{5000, 1}}, 1, nil); err == nil {
		t.Error("a server of pid 1 is no server")
	}
}
