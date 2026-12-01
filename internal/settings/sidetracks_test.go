package settings

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSideTracksFollowWorkUnlessSet(t *testing.T) {
	s := Settings{Engines: Engines{Claude: &Engine{Model: "opus"}, Cursor: &Engine{Model: "gpt-5"}}}
	s.Tracks.Set("work", &TrackType{Engine: "claude", Model: "sonnet", Effort: "high"})
	if e, m := s.RunsOn(SideKind); e != "claude" || m != "sonnet" {
		t.Errorf("unset side default = %q, %q; want Work's", e, m)
	}
	if got := s.EffortOn(SideKind, "claude"); got != "high" {
		t.Errorf("unset side effort = %q; want Work's", got)
	}
	if s.Tracks.Get(SideKind) != nil {
		t.Errorf("an unset side default reads as %+v", s.Tracks.Get(SideKind))
	}

	s.Tracks.Set(SideKind, &TrackType{Engine: "cursor"})
	if e, m := s.RunsOn(SideKind); e != "cursor" || m != "gpt-5" {
		t.Errorf("side on Cursor = %q, %q", e, m)
	}
	if e, m := s.RunsOn("work"); e != "claude" || m != "sonnet" {
		t.Errorf("work moved with side: %q, %q", e, m)
	}
	if got := s.EffortOn(SideKind, "claude"); got != "" {
		t.Errorf("side effort on an engine it isn't set for = %q", got)
	}
	if e, m := s.RunsOn("ask"); e != "claude" || m != "opus" {
		t.Errorf("ask followed side: %q, %q", e, m)
	}
}

func TestModelOn(t *testing.T) {
	s := Settings{Engines: Engines{Claude: &Engine{Model: "opus"}, Cursor: &Engine{}}}
	for _, tt := range []struct{ engine, model, want string }{
		{"claude", "haiku", "haiku"},
		{"claude", "", "opus"},
		{"cursor", "", ""},
		{"copilot", "", ""},
	} {
		if got := s.ModelOn(tt.engine, tt.model); got != tt.want {
			t.Errorf("ModelOn(%q, %q) = %q, want %q", tt.engine, tt.model, got, tt.want)
		}
	}
}

func TestSideModelsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.yaml")
	if err := os.WriteFile(path, []byte("tracks:\n  work:\n    engine: claude # mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []SideModel{{Engine: "claude", Model: "haiku"}, {Engine: "cursor"}}
	s.Tracks.SideModels = want
	s.Tracks.Set(SideKind, &TrackType{Engine: "claude", Model: "sonnet", Effort: "low"})
	if err := Save(path, s); err != nil {
		t.Fatal(err)
	}
	back, err := Load(path)
	if err != nil || !reflect.DeepEqual(back.Tracks.SideModels, want) || *back.Tracks.Get(SideKind) != (TrackType{Engine: "claude", Model: "sonnet", Effort: "low"}) {
		t.Fatalf("read back %+v, %v", back.Tracks, err)
	}
	if data, _ := os.ReadFile(path); !strings.Contains(string(data), "# mine") {
		t.Errorf("saving dropped a comment:\n%s", data)
	}

	back.Tracks.SideModels = nil
	back.Tracks.Set(SideKind, nil)
	if err := Save(path, back); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); strings.Contains(string(data), "side") {
		t.Errorf("clearing the side settings left them in the file:\n%s", data)
	}
}
