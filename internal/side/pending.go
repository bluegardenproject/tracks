package side

import (
	"fmt"
	"slices"
	"strings"

	"github.com/bluegardenproject/tracks/internal/relay"
)

// Question is a question a side track asked its main track that the
// main track hasn't answered: its number on the main track's relay, and
// the side track's handle.
type Question struct {
	ID     int64
	Handle string
}

// Unanswered are the questions on a main track's relay, msgs, that the
// side tracks with handles asked it and no answer replies to, oldest
// first.
func Unanswered(msgs []relay.Message, handles []string) []Question {
	var out []Question
	for _, q := range relay.Open(msgs) {
		if q.To == relay.TrackHandle && slices.Contains(handles, q.From) {
			out = append(out, Question{ID: q.ID, Handle: q.From})
		}
	}
	return out
}

// Asked are the numbers of the questions in qs that handle asked.
func Asked(qs []Question, handle string) []int64 {
	var out []int64
	for _, q := range qs {
		if q.Handle == handle {
			out = append(out, q.ID)
		}
	}
	return out
}

// WaitsFor is what a side track waits for while its main track hasn't
// answered the questions ids: "your answer to #371"; "" for none.
func WaitsFor(ids []int64) string {
	if len(ids) == 0 {
		return ""
	}
	nums := make([]string, len(ids))
	for i, id := range ids {
		nums[i] = fmt.Sprintf("#%d", id)
	}
	noun := "answer"
	if len(ids) > 1 {
		noun = "answers"
	}
	return "your " + noun + " to " + strings.Join(nums, ", ")
}

// Pending is what waits on a main track: the questions its side tracks
// asked it that it hasn't answered. What else waits on it (the decisions
// waiting for the user, trains.md's Phase 3 step 3) goes here too, and
// into Restarted.
type Pending struct {
	Questions []Question
}

// Empty reports whether nothing waits.
func (p Pending) Empty() bool { return len(p.Questions) == 0 }

// Restarted is the event that tells a main track, as Tracks reopens it,
// what waits on it; false when nothing does.
func Restarted(p Pending) (string, bool) {
	if p.Empty() {
		return "", false
	}
	var handles []string
	for _, q := range p.Questions {
		if !slices.Contains(handles, q.Handle) {
			handles = append(handles, q.Handle)
		}
	}
	waits := make([]string, len(handles))
	for i, h := range handles {
		waits[i] = "@" + h + " waits for " + WaitsFor(Asked(p.Questions, h))
	}
	return "Tracks started again, and this is still open: " + strings.Join(waits, "; ") + ". " +
		"tracks relay show <number> prints a question; answer it with " +
		"tracks relay send --to <handle> --kind answer --reply-to <number>.", true
}
