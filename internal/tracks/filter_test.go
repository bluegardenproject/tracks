package tracks

import (
	"context"
	"errors"
	"testing"

	"github.com/bluegardenproject/tracks/internal/track"
)

func TestStationFilter(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	var ids []string
	for _, prompt := range []string{"one", "two", "three"} {
		got, err := f.svc.Create(ctx, Request{Kind: track.Ask, Prompt: prompt}, func(string) {})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, got.Track.ID)
	}
	if err := f.svc.End(ctx, ids[1]); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Archive(ctx, ids[1], false); err != nil {
		t.Fatal(err)
	}

	listed, filter, err := f.svc.Station(ctx)
	if err != nil || filter.On() || len(listed) != 2 {
		t.Fatalf("Station unfiltered = %d tracks, %+v, %v; want the two open ones", len(listed), filter, err)
	}

	var p Problem
	if err := f.svc.SetFilter(ctx, track.Filter{Started: track.Between, From: "2026-09-02", To: "2026-09-01"}); !errors.As(err, &p) {
		t.Errorf("an invalid filter: %v, want a problem", err)
	}
	want := track.Filter{Statuses: []string{"active"}, Started: track.Today}
	if err := f.svc.SetFilter(ctx, want); err != nil {
		t.Fatal(err)
	}
	listed, filter, err = f.svc.Station(ctx)
	if err != nil || filter.String() != want.String() || len(listed) != 2 {
		t.Fatalf("Station filtered = %+v, %+v, %v", listed, filter, err)
	}
	// In the order they were created, with their windows.
	if listed[0].ID != ids[0] || listed[1].ID != ids[2] || listed[1].Number == 0 || listed[1].Window == "" {
		t.Errorf("filtered = %+v, want one then three, with their windows", listed)
	}

	if err := f.svc.SetFilter(ctx, track.Filter{Archived: true}); err != nil {
		t.Fatal(err)
	}
	if listed, _, err := f.svc.Station(ctx); err != nil || len(listed) != 1 || listed[0].ID != ids[1] || listed[0].Number != 0 {
		t.Errorf("archived only = %+v, %v; want two, without a window", listed, err)
	}
	if err := f.svc.Unarchive(ctx, ids[1]); err != nil {
		t.Fatal(err)
	}
	if listed, _, _ := f.svc.Station(ctx); len(listed) != 0 {
		t.Errorf("after Unarchive, archived only = %+v", listed)
	}

	if err := f.svc.SetFilter(ctx, track.Filter{}); err != nil {
		t.Fatal(err)
	}
	listed, filter, _ = f.svc.Station(ctx)
	if filter.On() || len(listed) != 3 || listed[0].ID != ids[0] || listed[1].ID != ids[1] || listed[2].ID != ids[2] {
		t.Errorf("cleared: %+v, %+v; want all three, ended two in its place", listed, filter)
	}
}

func TestStationUnfolded(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	var ids []string
	for _, prompt := range []string{"one", "two"} {
		got, err := f.svc.Create(ctx, Request{Kind: track.Ask, Prompt: prompt}, func(string) {})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, got.Track.ID)
	}
	unfolded := func() map[string]bool {
		t.Helper()
		listed, _, err := f.svc.Station(ctx)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{}
		for _, l := range listed {
			got[l.ID] = l.Unfolded
		}
		return got
	}
	if got := unfolded(); got[ids[0]] || got[ids[1]] {
		t.Fatalf("folded is the default: %v", got)
	}
	if err := f.svc.SetUnfolded(ctx, ids[1], true); err != nil {
		t.Fatal(err)
	}
	if got := unfolded(); got[ids[0]] || !got[ids[1]] {
		t.Errorf("after unfolding two: %v", got)
	}
	if err := f.svc.SetUnfolded(ctx, ids[1], false); err != nil {
		t.Fatal(err)
	}
	if got := unfolded(); got[ids[1]] {
		t.Errorf("after folding it again: %v", got)
	}
	var p Problem
	if err := f.svc.SetUnfolded(ctx, "gone", true); !errors.As(err, &p) {
		t.Errorf("unfolding a track that's gone: %v, want a problem", err)
	}
}
