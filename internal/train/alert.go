package train

import "github.com/bluegardenproject/tracks/internal/track"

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
	switch {
	case tr.Agent == Reviewer:
		again = "tracks review"
	case kind == "":
		again = "tracks train start <plugin>/<train>"
	}
	what := "with the task again"
	if tr.Agent == Reviewer {
		what = "for a new review"
	}
	switch s {
	case track.ActionRequired:
		return who + " has waited over a minute for an answer in its pane: Claude's trust question or another prompt. " +
			"Only the user can answer it there, so tell the user. If its task is no longer needed, run " + end + ".", true
	case track.Exited:
		return who + ": its agent exited without a report. A train can't be started again where it is: run " + end +
			", then " + again + " " + what + ".", true
	case track.Error:
		if tr.Agent == Reviewer {
			// Its report, which says it didn't run, tells the track.
			return "", false
		}
		return who + ": its run ended with an error. Tracks knows no more: its pane shows what the agent printed. Run " + end +
			", then " + again + " " + what + ".", true
	}
	return "", false
}
