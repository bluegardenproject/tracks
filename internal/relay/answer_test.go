package relay

import (
	"strings"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/internal/golden"
)

func TestTheUsersAnswerIsntFenced(t *testing.T) {
	at := time.Date(2026, 11, 30, 15, 4, 0, 0, time.Local)
	report := Message{ID: 7, From: "side-1", To: TrackHandle, Kind: Report, Body: "Done.", At: at}
	answer := Message{ID: 8, From: UserHandle, To: TrackHandle, Kind: Answer, At: at,
		Body: "Decision #3: Merge #283 first?\nThe user chose: Approve\n\nAnd said:\nThen #284."}
	got := FormatAll([]Message{report, answer})
	golden.Check(t, "testdata/answer.golden", got+"\n")
	if !strings.HasPrefix(got, UserLead) {
		t.Errorf("a relay with the user's answer should start with UserLead:\n%s", got)
	}
	if !strings.Contains(got, "```\nDone.\n```") || strings.Contains(got, "```\nDecision #3") {
		t.Errorf("only the side track's report should be fenced:\n%s", got)
	}
	if strings.HasPrefix(FormatAll([]Message{report}), UserLead) {
		t.Error("a relay without the user's answer keeps Lead")
	}
	// Only Tracks writes @user's answers; an @user message of another
	// kind, which nothing sends, stays fenced.
	if FromUser(Message{From: UserHandle, Kind: Report}) || FromUser(Message{From: "user-1", Kind: Answer}) {
		t.Error("FromUser took a message that isn't the user's answer")
	}
	if err := CheckSend(TrackHandle, UserHandle, Answer, "Yes."); err == nil {
		t.Error("an agent may not send as or to @user")
	}
}
