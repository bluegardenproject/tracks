package train

import "github.com/bluegardenproject/tracks/internal/track"

// Watched says whether a's trains tell their track when they need
// someone. The reviewer's don't yet: its track hears of a review that
// ran with no report through its report, and waits on tracks review.
func (a Agent) Watched() bool { return a != Reviewer }

// Alert is the event that tells the track that started train tr it's in
// status s, which needs someone, and what the track can do; kind is the
// train's kind, "" when unknown. False for a status that needs no one.
func Alert(tr Train, kind string, s track.Status) (string, bool) {
	who := "@" + tr.Handle
	if l := tr.Label(); l != tr.Handle {
		who += ", train " + l
	}
	end := "tracks train end " + tr.Handle
	again := "tracks train start " + kind
	if kind == "" {
		again = "tracks train start <plugin>/<train>"
	}
	switch s {
	case track.ActionRequired:
		return who + " has waited over a minute for an answer in its pane: Claude's trust question or another prompt. " +
			"Only the user can answer it there, so tell the user. If its task is no longer needed, run " + end + ".", true
	case track.Exited:
		return who + ": its agent exited without a report. A train can't be started again where it is: run " + end +
			", then " + again + " with the task again.", true
	case track.Error:
		return who + ": its run ended with an error. Tracks knows no more: its pane shows what the agent printed. Run " + end +
			", then " + again + " with the task again.", true
	}
	return "", false
}
