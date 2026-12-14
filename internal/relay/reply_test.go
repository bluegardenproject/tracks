package relay

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCheckReply(t *testing.T) {
	asked := Message{ID: 371, From: "side-1", To: "track", Kind: Question}
	answer := Message{From: "track", To: "side-1", Kind: Answer}
	for _, tc := range []struct {
		name string
		m, q Message
		want string // "" when it may reply
	}{
		{"the main track answers its side track", answer, asked, ""},
		{"a side track answers its main track",
			Message{From: "side-1", To: "track", Kind: Answer}, Message{ID: 5, From: "track", To: "side-1", Kind: Question}, ""},
		{"a side track answers another",
			Message{From: "side-2", To: "side-1", Kind: Answer}, Message{ID: 6, From: "side-1", To: "side-2", Kind: Question}, ""},
		{"a report replies", Message{From: "track", To: "side-1", Kind: Report}, asked, "only an answer"},
		{"a question replies", Message{From: "track", To: "side-1", Kind: Question}, asked, "only an answer"},
		{"it answers a report", answer, Message{ID: 9, From: "side-1", To: "track", Kind: Report}, ""},
		{"it answers a report sent to someone else", answer, Message{ID: 9, From: "side-1", To: "side-2", Kind: Report}, "#9 asked"},
		{"it answers a report to another reporter", Message{From: "track", To: "side-2", Kind: Answer},
			Message{ID: 9, From: "side-1", To: "track", Kind: Report}, "send the answer to it, --to side-1"},
		{"it answers an event", answer, Message{ID: 9, From: "side-1", To: "track", Kind: Event}, "#9 is an event, not a question or a report"},
		{"it answers a notice", answer, Message{ID: 9, From: TracksHandle, Kind: Notice}, "#9 is a notice, not a question or a report"},
		{"it answers its own question",
			Message{From: "side-1", To: "track", Kind: Answer}, asked, "#371 asked @track, not @side-1"},
		{"it answers another's question",
			Message{From: "side-2", To: "side-1", Kind: Answer}, asked, "#371 asked @track, not @side-2"},
		{"it answers someone else than the asker",
			Message{From: "track", To: "side-2", Kind: Answer}, asked, "send the answer to it, --to side-1"},
	} {
		err := CheckReply(tc.m, tc.q)
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%s: %v", tc.name, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%s: %v, want %q", tc.name, err, tc.want)
		}
	}
	if err := CheckReply(Message{Kind: Report}, asked); !errors.Is(err, ErrNotAnswer) {
		t.Errorf("a report's error is %v, want ErrNotAnswer", err)
	}
}

func TestOpen(t *testing.T) {
	msgs := []Message{
		{ID: 1, From: "side-1", To: "track", Kind: Question},
		{ID: 2, From: "side-2", To: "track", Kind: Question},
		{ID: 3, From: "track", To: "side-1", Kind: Answer, ReplyTo: 1},
		{ID: 4, From: "track", To: "side-2", Kind: Answer}, // names no question
		{ID: 5, From: "track", To: "side-2", Kind: Report, ReplyTo: 2},
		{ID: 6, From: "track", To: "side-1", Kind: Question},
		{ID: 7, From: "side-1", To: "side-2", Kind: Question},
		{ID: 8, From: "side-2", To: "side-1", Kind: Answer, ReplyTo: 7},
	}
	var got []int64
	for _, m := range Open(msgs) {
		got = append(got, m.ID)
	}
	if want := []int64{2, 6}; !slices.Equal(got, want) {
		t.Errorf("Open = %v, want %v", got, want)
	}
	if got := Open(nil); got != nil {
		t.Errorf("Open(nil) = %v", got)
	}
}

func TestFormatShowsWhatAnAnswerAnswers(t *testing.T) {
	m := Message{ID: 9, From: "track", To: "side-1", Kind: Answer, Body: "Yes.", At: time.Unix(0, 0), ReplyTo: 371}
	head, _, _ := strings.Cut(Format(m, true), "\n")
	if !strings.HasSuffix(head, " · answer · "+time.Unix(0, 0).Local().Format("2006-01-02 15:04")+" · answers #371") {
		t.Errorf("head: %q", head)
	}
	plain, _, _ := strings.Cut(Format(Message{ID: 10, From: "track", To: "side-1", Kind: Answer, Body: "x", At: time.Unix(0, 0)}, true), "\n")
	if strings.Contains(plain, "answers") {
		t.Errorf("an answer naming no question: %q", plain)
	}
}

func TestReplyToInJSON(t *testing.T) {
	b, err := json.Marshal(Message{ID: 1, Kind: Answer})
	if err != nil || strings.Contains(string(b), "reply_to") {
		t.Errorf("a message replying to nothing marshals reply_to: %s, %v", b, err)
	}
	var m Message
	if err := json.Unmarshal([]byte(`{"id":2,"kind":"answer","reply_to":371}`), &m); err != nil || m.ReplyTo != 371 {
		t.Errorf("unmarshalled %+v, %v", m, err)
	}
}
