package tracks

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/side"
	"github.com/bluegardenproject/tracks/internal/track"
)

// endOnDone ends side track t, as `tracks side end` does, once its
// report m to its main track says it's done and side.EndsOnDone agrees:
// a side track with no pull request has no merge to end it. It follows
// the switch that ends side tracks on merge, and tells the main track
// what it did, in a notice after the report.
func (s *Service) endOnDone(ctx context.Context, t track.Track, m relay.Message) {
	if m.Outcome != relay.Done {
		return
	}
	if gh, err := s.githubSettings(); err != nil || !gh.EndsOnMerge() {
		return
	}
	main, err := s.Store.Track(ctx, t.Parent)
	if err != nil || !main.Open() {
		return
	}
	now, err := s.Store.Track(ctx, t.ID)
	if err != nil {
		return
	}
	log, err := s.Store.RelayLog(ctx, t.Parent)
	if err != nil {
		return
	}
	waiting := side.Asked(side.Unanswered(log, []string{t.Side}), t.Side)
	if !side.EndsOnDone(now, m.Outcome, waiting) {
		return
	}
	who := fmt.Sprintf("@%s, side track %s: ", t.Side, gitHubText(cmp.Or(now.Title, now.Name)))
	if err := s.End(ctx, now.ID); err != nil {
		msg := strings.TrimSuffix(strings.Join(strings.Fields(err.Error()), " "), ".")
		_ = s.notice(ctx, t.Parent, who+"it reported done, and Tracks couldn't end it: "+msg+".")
		return
	}
	_ = s.notice(ctx, t.Parent, who+"it reported done with no pull request. Tracks ended the side track.")
}
