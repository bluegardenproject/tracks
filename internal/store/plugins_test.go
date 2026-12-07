package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestPluginsRoundTrip(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "tracks.db"))
	p := Plugin{Name: "acme", Source: "https://example.com/acme.git", Ref: "v1", Pinned: "abc", Dir: "/p/acme/abc",
		Enabled: true, Approved: `{"components":[]}`}
	added, err := s.AddPlugin(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	if added.ID == 0 || added.InstalledAt.IsZero() || added.Pinned != "abc" || !added.Enabled || added.Local || added.Settings != "{}" {
		t.Fatalf("added %+v", added)
	}
	if err := s.SetPluginSettings(ctx, "acme", `{"adr_dir":"docs/adr"}`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddPlugin(ctx, p); !errors.Is(err, ErrNameTaken) {
		t.Errorf("same name: %v", err)
	}
	added.Pinned, added.Dir, added.Approved = "def", "/p/acme/def/plugins/acme", `{"components":[{}]}`
	updated, err := s.UpdatePlugin(ctx, added)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Pinned != "def" || updated.Dir != "/p/acme/def/plugins/acme" || updated.Subdir() != "plugins/acme" || updated.Approved != added.Approved || updated.Ref != "v1" || updated.Settings != `{"adr_dir":"docs/adr"}` {
		t.Errorf("updated %+v", updated)
	}
	if err := s.SetPluginEnabled(ctx, "acme", false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddPlugin(ctx, Plugin{Name: "local", Source: "/src/x", Local: true, Dir: "/p/local/local", Approved: "{}"}); err != nil {
		t.Fatal(err)
	}
	all, err := s.Plugins(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || all[0].Name != "acme" || all[0].Enabled || !all[1].Local {
		t.Errorf("plugins %+v", all)
	}
	if err := s.DeletePlugin(ctx, "acme"); err != nil {
		t.Fatal(err)
	}
	for _, err := range []error{
		s.DeletePlugin(ctx, "acme"),
		s.SetPluginEnabled(ctx, "acme", true),
		s.SetPluginSettings(ctx, "acme", `{}`),
		func() error { _, err := s.Plugin(ctx, "acme"); return err }(),
		func() error { _, err := s.UpdatePlugin(ctx, added); return err }(),
	} {
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("gone: %v", err)
		}
	}
}

func TestPluginSubdir(t *testing.T) {
	tests := []struct {
		p    Plugin
		want string
	}{
		{Plugin{Name: "acme", Pinned: "abc", Dir: "/s/plugins/acme/abc"}, ""},
		{Plugin{Name: "acme", Pinned: "abc", Dir: "/s/plugins/acme/abc/plugins/acme"}, "plugins/acme"},
		{Plugin{Name: "acme", Pinned: "abc", Dir: "/s/plugins/acme/abc/x"}, "x"},
		{Plugin{Name: "acme", Pinned: "abc", Dir: "/s/plugins/acme/abcd"}, ""},
		{Plugin{Name: "acme", Local: true, Dir: "/s/plugins/acme/local"}, ""},
	}
	for _, tt := range tests {
		if got := tt.p.Subdir(); got != tt.want {
			t.Errorf("%+v.Subdir() = %q, want %q", tt.p, got, tt.want)
		}
	}
}
