package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/internal/mergeplan"
	"github.com/bluegardenproject/tracks/internal/track"
)

func TestMergePlansStore(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "tracks.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	now := time.UnixMilli(1_790_000_000_000)
	if err := s.AddTrack(ctx, track.Track{ID: "t1", Kind: track.Work, Name: "main", Engine: "claude", CreatedAt: now}); err != nil {
		t.Fatal(err)
	}

	p, err := s.AddMergePlan(ctx, mergeplan.Plan{
		Track:      "t1",
		State:      mergeplan.Pending,
		DecisionID: 7,
		Items: []mergeplan.Item{
			{URL: "https://github.com/acme/api/pull/1", Repo: "acme/api", Number: 1, SHA: "aaaaaaa", State: mergeplan.ItemWaiting},
			{URL: "https://github.com/acme/api/pull/2", Repo: "acme/api", Number: 2, SHA: "bbbbbbb", State: mergeplan.ItemWaiting},
		},
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.ID == 0 || len(p.Items) != 2 || p.Items[1].Position != 1 {
		t.Fatalf("AddMergePlan = %+v", p)
	}

	got, err := s.MergePlanByDecision(ctx, 7)
	if err != nil || got.ID != p.ID || len(got.Items) != 2 {
		t.Fatalf("MergePlanByDecision = %+v, %v", got, err)
	}
	if _, err := s.MergePlanByDecision(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing decision = %v, want ErrNotFound", err)
	}

	p.State = mergeplan.Paused
	p.DecisionID = 8
	p.Items[0].State = mergeplan.ItemPaused
	p.Items[0].PendingSHA = "ccccccc"
	p.Items[0].Reason = "head commit changed"
	p.UpdatedAt = now.Add(time.Minute)
	if err := s.SaveMergePlan(ctx, p); err != nil {
		t.Fatal(err)
	}

	got, err = s.MergePlan(ctx, p.ID)
	if err != nil || got.State != mergeplan.Paused || got.Items[0].PendingSHA != "ccccccc" || got.Items[0].Reason != "head commit changed" {
		t.Fatalf("after SaveMergePlan = %+v, %v", got, err)
	}

	active, err := s.ActiveMergePlans(ctx)
	if err != nil || len(active) != 1 {
		t.Fatalf("ActiveMergePlans = %+v, %v", active, err)
	}

	n, err := s.CancelTrackMergePlans(ctx, "t1", now.Add(2*time.Minute))
	if err != nil || n != 1 {
		t.Fatalf("CancelTrackMergePlans = %d, %v", n, err)
	}
	active, err = s.ActiveMergePlans(ctx)
	if err != nil || len(active) != 0 {
		t.Fatalf("after cancel ActiveMergePlans = %+v, %v", active, err)
	}
	all, err := s.TrackMergePlans(ctx, "t1")
	if err != nil || len(all) != 1 || all[0].State != mergeplan.Cancelled {
		t.Fatalf("TrackMergePlans = %+v, %v", all, err)
	}
}
