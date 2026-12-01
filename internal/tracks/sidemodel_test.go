package tracks

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/settings"
	"github.com/bluegardenproject/tracks/internal/track"
)

// sideModelFixture is a fixture with Claude Code, on opus, and Cursor,
// on gpt-5, and a main track; Work tracks run on Claude Code's sonnet.
func sideModelFixture(t *testing.T) (*fixture, track.Track) {
	t.Helper()
	f := newFixture(t)
	f.engines = settings.Engines{
		Claude: &settings.Engine{Model: "opus"},
		Cursor: &settings.Engine{Model: "gpt-5"},
	}
	f.types.Set("work", &settings.TrackType{Engine: "claude", Model: "sonnet", Effort: "high"})
	main, err := f.svc.Create(context.Background(), Request{Kind: track.Work, Name: "api-cache", Repos: []string{"api"}, Prompt: "Cache"}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	return f, main.Track
}

func newSide(f *fixture, main track.Track, engine, model string) (Created, error) {
	return f.svc.Create(context.Background(), Request{Kind: track.Work, Name: "relay-store", Prompt: "Store the relay",
		Parent: main.ID, Side: true, NoDraft: true, Engine: engine, Model: model}, func(string) {})
}

func unread(t *testing.T, f *fixture, main track.Track) []string {
	t.Helper()
	msgs, err := f.store.RelayUnread(context.Background(), main.ID, relay.TrackHandle)
	if err != nil {
		t.Fatal(err)
	}
	var bodies []string
	for _, m := range msgs {
		bodies = append(bodies, m.Body)
	}
	return bodies
}

func TestSideTrackRunsOnItsDefault(t *testing.T) {
	f, main := sideModelFixture(t)
	got, err := newSide(f, main, "", "")
	if err != nil || got.Track.Engine != "claude" || got.Track.Model != "sonnet" || got.Track.Effort != "high" {
		t.Fatalf("unset side default: %+v, %v; want Work's: claude, sonnet, high", got.Track, err)
	}

	f.types.Set(settings.SideKind, &settings.TrackType{Engine: "claude", Model: "haiku", Effort: "low"})
	f.types.SideModels = []settings.SideModel{{Engine: "cursor"}, {Engine: "claude", Model: "opus"}}
	if got, err = newSide(f, main, "", ""); err != nil || got.Track.Model != "haiku" || got.Track.Effort != "low" {
		t.Errorf("side default: %+v, %v; want haiku at low effort", got.Track, err)
	}
	if got, err = newSide(f, main, "claude", "haiku"); err != nil || got.Track.Model != "haiku" || got.Track.Effort != "low" {
		t.Errorf("the default asked for by name: %+v, %v; want it with its effort", got.Track, err)
	}
	if got, err = newSide(f, main, "claude", "opus"); err != nil || got.Track.Model != "opus" || got.Track.Effort != "" {
		t.Errorf("an allowed model: %+v, %v; want opus on the engine's own effort", got.Track, err)
	}
	if got, err = newSide(f, main, "cursor", ""); err != nil || got.Track.Engine != "cursor" || got.Track.Model != "gpt-5" {
		t.Errorf("an allowed engine's default: %+v, %v; want Cursor on gpt-5", got.Track, err)
	}
}

func TestSideTrackModelOutsideTheList(t *testing.T) {
	f, main := sideModelFixture(t)
	var problem Problem
	_, err := newSide(f, main, "claude", "haiku")
	if !errors.As(err, &problem) || !strings.Contains(err.Error(), "hasn't allowed other models") {
		t.Errorf("an empty list: %v; want a Problem saying so", err)
	}

	f.types.SideModels = []settings.SideModel{{Engine: "claude", Model: "opus"}}
	_, err = newSide(f, main, "claude", "haiku")
	if !errors.As(err, &problem) {
		t.Fatalf("outside the list: %v; want a Problem", err)
	}
	for _, want := range []string{"--engine claude --model haiku", "--engine claude --model sonnet (the default)", "--engine claude --model opus"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("refusal %q lacks %q", err, want)
		}
	}
	if sides, err := f.svc.SideTracks(context.Background(), main.ID); err != nil || len(sides) != 0 {
		t.Errorf("a refused side track left %+v, %v", sides, err)
	}
}

func TestSideTrackKeepsAModelSettingsAllow(t *testing.T) {
	f, main := sideModelFixture(t)
	f.types.Set(settings.SideKind, &settings.TrackType{Engine: "cursor", Model: "gemini-4-neon[context=300k]"})
	f.types.SideModels = []settings.SideModel{{Engine: "claude", Model: "claude-opus-5-5"}}
	for engine, model := range map[string]string{"": "gemini-4-neon[context=300k]", "claude": "claude-opus-5-5"} {
		got, err := newSide(f, main, engine, model)
		if err != nil || got.Track.Model != model {
			t.Errorf("%q: started on %q, %v; want %q as chosen, whatever the engines list", engine, got.Track.Model, err, model)
		}
	}
	for _, body := range unread(t, f, main) {
		if strings.Contains(body, "isn't offered") {
			t.Errorf("relay %q; a model is never swapped out", body)
		}
	}
}

func TestSideModels(t *testing.T) {
	f, _ := sideModelFixture(t)
	f.types.SideModels = []settings.SideModel{{Engine: "cursor"}, {Engine: "claude", Model: "haiku"}, {Engine: "cursor", Model: "gpt-5"}}
	def, allowed, err := f.svc.SideModels()
	if err != nil || def.Engine != "claude" || def.Model != "sonnet" || len(allowed) != 2 || allowed[0].Model != "gpt-5" || allowed[1].Model != "haiku" {
		t.Errorf("SideModels = %+v, %+v, %v; want Work's sonnet and the list with the engines' defaults resolved, once each", def, allowed, err)
	}
}

func TestSideTrackOnAnEngineThatIsntAdded(t *testing.T) {
	f, main := sideModelFixture(t)
	f.engines.Cursor = nil
	f.types.Set(settings.SideKind, &settings.TrackType{Engine: "cursor"})
	var problem Problem
	if _, err := newSide(f, main, "", ""); !errors.As(err, &problem) || !strings.Contains(err.Error(), "for Side tracks") {
		t.Errorf("a side default on an engine that isn't added: %v; want a Problem naming Side tracks", err)
	}
}
