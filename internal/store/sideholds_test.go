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

func TestSideHolds(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "tracks.db"))
	for _, id := range []string{"a", "b"} {
		if err := s.AddTrack(ctx, track.Track{ID: id, Kind: track.Work, Name: id, Engine: "claude", CreatedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	const one, two = "https://github.com/acme/api/pull/1", "https://github.com/acme/api/pull/2"
	for _, h := range []SideHold{{"a", two, false, false}, {"a", one, true, false}, {"b", one, false, false}} {
		if err := s.AddSideHold(ctx, h); err != nil {
			t.Fatal(err)
		}
	}
	// Told, and dead, once stay so.
	for _, h := range []SideHold{{"a", two, true, false}, {"a", two, false, true}, {"a", two, false, false}} {
		if err := s.AddSideHold(ctx, h); err != nil {
			t.Fatal(err)
		}
	}
	want := []SideHold{{"a", one, true, false}, {"a", two, true, true}, {"b", one, false, false}}
	if got, err := s.SideHolds(ctx); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("holds %+v, %v; want %+v", got, err, want)
	}
	if err := s.AddSideHold(ctx, SideHold{Track: "gone", URL: one}); !errors.Is(err, ErrNotFound) {
		t.Errorf("a hold of no track: %v", err)
	}
	if err := s.DropSideHold(ctx, "a", one); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteTrack(ctx, "b"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.SideHolds(ctx); !reflect.DeepEqual(got, []SideHold{{"a", two, true, true}}) {
		t.Errorf("after dropping one and deleting a track: %+v", got)
	}
}
