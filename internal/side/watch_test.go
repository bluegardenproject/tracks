package side

import (
	"strings"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/internal/track"
)

func TestStep(t *testing.T) {
	t0 := time.Unix(1000, 0)
	at := func(d time.Duration) time.Time { return t0.Add(d) }
	waiting := Began(track.ActionRequired, t0)
	for _, tc := range []struct {
		name string
		ep   Episode
		now  track.Status
		at   time.Time
		want Episode
		post bool
	}{
		{"still active", Began(track.Active, t0), track.Active, at(time.Hour), Began(track.Active, t0), false},
		{"turns active", Began(track.ActionRequired, t0), track.Active, at(time.Second), Began(track.Active, at(time.Second)), false},
		{"waits a moment", waiting, track.ActionRequired, at(Wait - time.Second), waiting, false},
		{"has waited a minute", waiting, track.ActionRequired, at(Wait), Episode{track.ActionRequired, t0, true}, true},
		{"waits on, told", Episode{track.ActionRequired, t0, true}, track.ActionRequired, at(time.Hour), Episode{track.ActionRequired, t0, true}, false},
		{"starts waiting", Began(track.Active, t0), track.ActionRequired, at(time.Hour), Began(track.ActionRequired, at(time.Hour)), false},
		{"its agent exits", Began(track.Active, t0), track.Exited, at(time.Second), Episode{track.Exited, at(time.Second), true}, true},
		{"seen exiting, not told", Began(track.Exited, t0), track.Exited, at(time.Second), Episode{track.Exited, t0, true}, true},
		{"exited, told", Episode{track.Exited, t0, true}, track.Exited, at(time.Hour), Episode{track.Exited, t0, true}, false},
		{"its agent fails", Began(track.ActionRequired, t0), track.Error, at(time.Second), Episode{track.Error, at(time.Second), true}, true},
		{"failed, told", Episode{track.Error, t0, true}, track.Error, at(time.Hour), Episode{track.Error, t0, true}, false},
		{"exited, then failed", Episode{track.Exited, t0, true}, track.Error, at(time.Second), Episode{track.Error, at(time.Second), true}, true},
		{"restarted", Episode{track.Exited, t0, true}, track.Active, at(time.Second), Began(track.Active, at(time.Second)), false},
		{"found exited", Found(track.Exited, t0), track.Exited, at(time.Second), Found(track.Exited, t0), false},
		{"found failed", Found(track.Error, t0), track.Error, at(time.Second), Found(track.Error, t0), false},
		{"found waiting, a minute on", Found(track.ActionRequired, t0), track.ActionRequired, at(Wait), Episode{track.ActionRequired, t0, true}, true},
		{"ended", Episode{track.Exited, t0, true}, track.Done, at(time.Second), Began(track.Done, at(time.Second)), false},
	} {
		got, post := Step(tc.ep, tc.now, tc.at)
		if got != tc.want || post != tc.post {
			t.Errorf("%s: %+v, %v; want %+v, %v", tc.name, got, post, tc.want, tc.post)
		}
	}
}

func TestAlert(t *testing.T) {
	st := track.Track{Name: "relay-store", Title: "Relay store", Side: "side-1"}
	for _, tc := range []struct {
		status track.Status
		code   string
		want   []string
	}{
		{track.ActionRequired, "", []string{"@side-1, side track Relay store", "answer", "tell the user"}},
		{track.Exited, "0", []string{"agent exited", "tracks side restart side-1", "tracks side end side-1"}},
		{track.Error, "137", []string{"with code 137", "tracks side restart side-1"}},
		{track.Error, "", []string{"with an error", "tracks side restart side-1"}},
	} {
		got, ok := Alert(st, tc.status, tc.code)
		if !ok {
			t.Errorf("%s: no alert", tc.status.ID)
		}
		for _, w := range tc.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: %q lacks %q", tc.status.ID, got, w)
			}
		}
	}
	for _, s := range []track.Status{track.Active, track.Done, track.Closed} {
		if body, ok := Alert(st, s, ""); ok {
			t.Errorf("%s needs no one, yet: %q", s.ID, body)
		}
	}
}
