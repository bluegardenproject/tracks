package side

import (
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/track"
)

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
