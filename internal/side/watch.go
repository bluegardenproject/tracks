package side

import (
	"cmp"
	"time"

	"github.com/bluegardenproject/tracks/internal/track"
)

// Wait is how long a side track waits for an answer in its window
// before its main track hears of it: a prompt answered at once wakes
// no one.
const Wait = time.Minute

// Episode is a side track's status since it last changed, and whether
// its main track heard of it.
type Episode struct {
	Status track.Status
	Since  time.Time
	Told   bool
}

// Began is the episode that starts when a side track's status turns to
// now, at at.
func Began(now track.Status, at time.Time) Episode {
	return Episode{Status: now, Since: at}
}

// Found is the episode of a side track found in status now without
// Tracks having seen it turn to it, as after the daemon started again:
// an agent's exit was told when it was seen, and a wait counts from
// at.
func Found(now track.Status, at time.Time) Episode {
	return Episode{Status: now, Since: at, Told: now != track.ActionRequired}
}

// Step is ep once its side track's status is now, at at, and whether
// its main track hears of it now: as its agent exits, with an error or
// without, and once a wait for an answer has lasted Wait. A main track
// hears of an episode once.
func Step(ep Episode, now track.Status, at time.Time) (Episode, bool) {
	if ep.Status.ID != now.ID {
		ep = Began(now, at)
	}
	if ep.Told {
		return ep, false
	}
	switch now {
	case track.Exited, track.Error:
	case track.ActionRequired:
		if at.Sub(ep.Since) < Wait {
			return ep, false
		}
	default:
		return ep, false
	}
	ep.Told = true
	return ep, true
}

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
