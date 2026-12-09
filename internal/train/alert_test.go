package train

import (
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/track"
)

func TestAlert(t *testing.T) {
	tr := Train{Handle: "investigate-1", Agent: "datadog/investigate", Plugin: "Datadog", Title: "Checkout 500s"}
	for _, tc := range []struct {
		status track.Status
		kind   string
		want   []string
	}{
		{track.ActionRequired, "datadog/investigate", []string{"@investigate-1, train [Datadog] Checkout 500s", "answer", "tell the user", "tracks train end investigate-1"}},
		{track.Exited, "datadog/investigate", []string{"agent exited", "tracks train end investigate-1", "tracks train start datadog/investigate"}},
		{track.Error, "datadog/investigate", []string{"error", "tracks train end investigate-1", "tracks train start datadog/investigate"}},
		{track.Exited, "", []string{"tracks train start <plugin>/<train>"}},
	} {
		got, ok := Alert(tr, tc.kind, tc.status)
		if !ok {
			t.Errorf("%s: no alert", tc.status.ID)
		}
		for _, w := range tc.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: %q lacks %q", tc.status.ID, got, w)
			}
		}
	}
	if got, _ := Alert(Train{Handle: "investigate-2"}, "", track.Exited); !strings.HasPrefix(got, "@investigate-2: ") {
		t.Errorf("a train with no label: %q; want its handle alone", got)
	}
	for _, s := range []track.Status{track.Active, track.Done, track.Closed} {
		if body, ok := Alert(tr, "", s); ok {
			t.Errorf("%s needs no one, yet: %q", s.ID, body)
		}
	}
}

func TestWatched(t *testing.T) {
	if Reviewer.Watched() || !Agent("datadog/investigate").Watched() {
		t.Errorf("watched: reviewer %v, plugin train %v; want false, true", Reviewer.Watched(), Agent("datadog/investigate").Watched())
	}
}
