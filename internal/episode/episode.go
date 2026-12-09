// Package episode decides when a track hears that an agent it started
// needs someone: a side track or a plugin train that exits, errors or
// waits for an answer. It's told once an episode.
package episode

import (
	"time"

	"github.com/bluegardenproject/tracks/internal/track"
)

// Wait is how long an agent waits for an answer in its window before
// its track hears of it: a prompt answered at once wakes no one.
const Wait = time.Minute

// Episode is an agent's status since it last changed, and whether its
// track heard of it.
type Episode struct {
	Status track.Status
	Since  time.Time
	Told   bool
}

// Began is the episode that starts when an agent's status turns to now,
// at at.
func Began(now track.Status, at time.Time) Episode {
	return Episode{Status: now, Since: at}
}

// Found is the episode of an agent found in status now without Tracks
// having seen it turn to it, as after the daemon started again: an
// agent's exit was told when it was seen, and a wait counts from at.
func Found(now track.Status, at time.Time) Episode {
	return Episode{Status: now, Since: at, Told: now != track.ActionRequired}
}

// Step is ep once its agent's status is now, at at, and whether its
// track hears of it now: as the agent exits, with an error or without,
// and once a wait for an answer has lasted Wait. A track hears of an
// episode once.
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
