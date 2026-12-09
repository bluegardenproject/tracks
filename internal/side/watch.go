package side

import (
	"cmp"

	"github.com/bluegardenproject/tracks/internal/track"
)

// Alert is the event that tells side track t's main track it's in
// status s, which needs someone, and what the main track can do; code
// is what its agent exited with, "" when unknown. False for a status
// that needs no one.
func Alert(t track.Track, s track.Status, code string) (string, bool) {
	who := "@" + t.Side + ", side track " + cmp.Or(t.Title, t.Name)
	restart := "tracks side restart " + t.Side
	switch s {
	case track.ActionRequired:
		return who + ", has waited over a minute for an answer in its window: a permission prompt or a question. " +
			"Only the user can answer it there, so tell the user.", true
	case track.Exited:
		return who + ": its agent exited. Run " + restart + " to start it again on its session, " +
			"or tracks side end " + t.Side + " if its work is done.", true
	case track.Error:
		how := "with an error"
		if code != "" {
			how = "with code " + code
		}
		return who + ": its agent exited " + how + ". Tracks knows no more: its window shows what the agent " +
			"printed. Run " + restart + " to start it again on its session.", true
	}
	return "", false
}
