package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/internal/track"
)

func TestTrains(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "tracks.db"))
	for _, id := range []string{"a", "b"} {
		if err := s.AddTrack(ctx, track.Track{ID: id, Kind: track.Work, Name: id, Engine: "claude", CreatedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	at := time.UnixMilli(1_700_000_000_000).UTC()
	first := TrainRecord{Track: "a", Handle: "daily-errors", Kind: "datadog/investigate", Title: "daily errors", DisplayName: "Acme Logs", At: at}
	second := TrainRecord{Track: "a", Handle: "investigate-1", Kind: "datadog/investigate", At: at.Add(time.Second)}
	for _, r := range []TrainRecord{second, first, {Track: "b", Handle: "other", Kind: "x/y", At: at}} {
		if err := s.AddTrain(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Trains(ctx, "a")
	if err != nil || len(got) != 2 || got[0] != first || got[1] != second {
		t.Fatalf("trains %+v, %v", got, err)
	}
	if err := s.AddTrain(ctx, first); err == nil {
		t.Error("a handle was given twice on a track")
	}
	if err := s.AddTrain(ctx, TrainRecord{Track: "gone", Handle: "x", Kind: "x/y", At: at}); !errors.Is(err, ErrNotFound) {
		t.Errorf("a train of no track: %v", err)
	}
	if err := s.DropTrain(ctx, "a", "investigate-1"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Trains(ctx, "a"); len(got) != 1 {
		t.Errorf("after DropTrain: %+v", got)
	}
	if err := s.DeleteTrack(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Trains(ctx, "a"); len(got) != 0 {
		t.Errorf("a deleted track's trains: %+v", got)
	}
	if got, _ := s.Trains(ctx, "b"); len(got) != 1 {
		t.Errorf("another track's: %+v", got)
	}
}
