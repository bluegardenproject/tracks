package tracks

import (
	"context"
	"regexp"

	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/train"
)

// joinedHandle is the handle a notice such as "@watch joined: …" starts
// with.
var joinedHandle = regexp.MustCompile(`^@([a-z][a-z0-9-]*) `)

// usedHandles are the handles track id ever gave to a train or side
// track, ended ones too: a late message to one must not reach a newer
// train. Trains on disk or in a pane, the plugin trains the store kept,
// side tracks, and everyone the relay's history names, for those from
// before the store kept trains. The caller holds s.reviewMu.
func (s *Service) usedHandles(ctx context.Context, id string) (map[string]bool, error) {
	used := map[string]bool{}
	states, err := s.trainStates(id, "")
	if err != nil {
		return nil, err
	}
	for _, st := range states {
		used[st.Handle] = true
	}
	if s.Reviewers != nil {
		if panes, err := s.Reviewers.Reviewers(); err == nil {
			for _, r := range panes[id] {
				used[r.Handle] = true
			}
		}
	}
	recs, err := s.Store.Trains(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, r := range recs {
		used[r.Handle] = true
	}
	sides, err := s.Store.SideTracks(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, st := range sides {
		used[st.Side] = true
	}
	log, err := s.Store.RelayLog(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, m := range log {
		used[m.From], used[m.To] = true, true
		if m.Kind == relay.Notice {
			if sub := joinedHandle.FindStringSubmatch(m.Body); sub != nil {
				used[sub[1]] = true
			}
		}
	}
	delete(used, "")
	return used, nil
}

// newTitledHandle is a handle for a new plugin train on track id with
// prefix, from its title when it has one.
func (s *Service) newTitledHandle(ctx context.Context, id, prefix, title string) (string, error) {
	used, err := s.usedHandles(ctx, id)
	if err != nil {
		return "", err
	}
	return train.HandleFromTitle(prefix, title, func(h string) bool { return used[h] })
}

// trainRecords are track id's plugin trains' records by handle.
func (s *Service) trainRecords(ctx context.Context, id string) (map[string]store.TrainRecord, error) {
	recs, err := s.Store.Trains(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make(map[string]store.TrainRecord, len(recs))
	for _, r := range recs {
		out[r.Handle] = r
	}
	return out, nil
}

// TrainLabels are the labels people see track id's trains under, by
// handle, for every plugin train it ever started, ended ones too, as
// the Relay Station names them beside their handles.
func (s *Service) TrainLabels(ctx context.Context, id string) (map[string]string, error) {
	recs, err := s.trainRecords(ctx, id)
	if err != nil || len(recs) == 0 {
		return nil, err
	}
	out := make(map[string]string, len(recs))
	for h, r := range recs {
		if r.DisplayName != "" {
			out[h] = train.Label(r.DisplayName, r.Title, h)
		}
	}
	return out, nil
}
