package plugins_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/bluegardenproject/tracks/internal/plugin"
	"github.com/bluegardenproject/tracks/internal/plugins"
	"github.com/bluegardenproject/tracks/internal/store"
)

func TestSettingsRoundTrip(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := store.Open(ctx, filepath.Join(dir, "tracks.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	srcDir := filepath.Join(dir, "sample")
	if err := os.MkdirAll(filepath.Join(srcDir, "briefs"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `protocol: 1
name: sample
settings:
  - { name: adr_dir, type: string, default: docs/adr }
  - { name: mode, type: string, values: [fast, deep], default: fast }
  - { name: strict, type: bool, default: true }
  - { name: limit, type: int, default: 5 }
components:
  - kind: train
    name: checker
    lifecycle: one-shot
    permissions: read
    brief: briefs/checker.md
`
	if err := os.WriteFile(filepath.Join(srcDir, "plugin.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "briefs", "checker.md"), []byte("check"), 0o644); err != nil {
		t.Fatal(err)
	}

	svc := plugins.Service{Store: db, Dir: filepath.Join(dir, "plugins")}
	if _, err := svc.Add(ctx, plugins.Source{Local: srcDir}, func(plugins.Proposal) (bool, error) { return true, nil }); err != nil {
		t.Fatal(err)
	}

	// Defaults before saving anything.
	got, err := svc.Settings(ctx, "sample")
	if err != nil {
		t.Fatal(err)
	}
	if got["adr_dir"] != "docs/adr" || got["mode"] != "fast" || got["strict"] != true || got["limit"] != 5 {
		t.Fatalf("defaults = %+v", got)
	}

	// Save valid values.
	if err := svc.SetSettings(ctx, "sample", map[string]any{
		"adr_dir": "adrs",
		"mode":    "deep",
		"strict":  false,
		"limit":   12,
	}); err != nil {
		t.Fatal(err)
	}
	got, err = svc.Settings(ctx, "sample")
	if err != nil {
		t.Fatal(err)
	}
	if got["adr_dir"] != "adrs" || got["mode"] != "deep" || got["strict"] != false || got["limit"] != 12 {
		t.Fatalf("saved = %+v", got)
	}

	// Invalid value is rejected.
	err = svc.SetSettings(ctx, "sample", map[string]any{"mode": "invalid"})
	var se plugin.SettingError
	if !errors.As(err, &se) || se.Name != "mode" {
		t.Errorf("invalid mode err = %v, want SettingError for mode", err)
	}
}
