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
	rv := Train{Handle: "reviewer-1", Agent: Reviewer}
	for _, st := range []track.Status{track.ActionRequired, track.Exited} {
		got, ok := Alert(rv, "", st)
		if !ok || !strings.HasPrefix(got, "@reviewer-1") || !strings.Contains(got, "tracks train end reviewer-1") && st == track.Exited {
			t.Errorf("reviewer %s: %q, %v", st.ID, got, ok)
		}
	}
	if got, _ := Alert(rv, "", track.Exited); !strings.Contains(got, "then tracks review for a new review") {
		t.Errorf("an exited reviewer: %q; want how to review again", got)
	}
	if body, ok := Alert(rv, "", track.Error); ok {
		t.Errorf("a review that didn't run is told by its report, yet: %q", body)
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
