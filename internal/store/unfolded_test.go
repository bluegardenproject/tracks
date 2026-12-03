package store

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/internal/track"
)

func TestUnfoldedIsKeptAndDroppedWithItsTrack(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "tracks.db")
	s := open(t, path)
	now := time.UnixMilli(1_790_000_000_000)
	for _, id := range []string{"a", "b"} {
		if err := s.AddTrack(ctx, track.Track{ID: id, Kind: track.Work, Name: id, Engine: "claude", CreatedAt: now}); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := s.Unfolded(ctx); err != nil || len(got) != 0 {
		t.Fatalf("Unfolded at first = %v, %v; want none", got, err)
	}
	for _, id := range []string{"a", "b", "a"} {
		if err := s.SetUnfolded(ctx, id, true); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()
	s = open(t, path)
	if got, err := s.Unfolded(ctx); err != nil || !reflect.DeepEqual(got, map[string]bool{"a": true, "b": true}) {
		t.Fatalf("Unfolded after reopening = %v, %v", got, err)
	}
	if err := s.SetUnfolded(ctx, "b", false); err != nil {
		t.Fatal(err)
	}
	if err := s.SetUnfolded(ctx, "b", false); err != nil {
		t.Errorf("folding a folded track: %v", err)
	}
	if err := s.DeleteTrack(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Unfolded(ctx); err != nil || len(got) != 0 {
		t.Errorf("Unfolded after folding b and deleting a = %v, %v; want none", got, err)
	}
	if err := s.SetUnfolded(ctx, "gone", true); !errors.Is(err, ErrNotFound) {
		t.Errorf("unfolding a track that doesn't exist: %v", err)
	}
}
