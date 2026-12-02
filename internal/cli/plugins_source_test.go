package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/bluegardenproject/tracks/internal/plugins"
	"github.com/bluegardenproject/tracks/internal/store"
)

func TestPluginsSourceLifecycle(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := store.Open(ctx, filepath.Join(dir, "tracks.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	srcDir := filepath.Join(dir, "my-plugin")
	if err := os.MkdirAll(filepath.Join(srcDir, "briefs"), 0o755); err != nil {
		t.Fatal(err)
	}
	v1 := `protocol: 1
name: my-plugin
settings:
  - { name: dir, type: string, default: docs }
components:
  - kind: train
    name: scout
    lifecycle: one-shot
    permissions: read
    brief: briefs/scout.md
`
	if err := os.WriteFile(filepath.Join(srcDir, "plugin.yaml"), []byte(v1), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "briefs", "scout.md"), []byte("scout"), 0o644); err != nil {
		t.Fatal(err)
	}

	ps := pluginsSource{svc: plugins.Service{Store: db, Dir: filepath.Join(dir, "plugins")}}

	// Decline leaves nothing installed.
	pending, err := ps.StartAdd(ctx, srcDir)
	if err != nil {
		t.Fatal(err)
	}
	if pending.Proposal.Manifest.Name != "my-plugin" {
		t.Fatalf("proposal name = %q", pending.Proposal.Manifest.Name)
	}
	if _, err := pending.Decide(false); !errors.Is(err, plugins.ErrDeclined) {
		t.Fatalf("decline err = %v, want ErrDeclined", err)
	}
	if list, err := ps.List(ctx); err != nil || len(list) != 0 {
		t.Fatalf("list after decline = %+v, %v", list, err)
	}

	// Approve installs it.
	pending, err = ps.StartAdd(ctx, srcDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pending.Decide(true); err != nil {
		t.Fatal(err)
	}
	list, err := ps.List(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if list[0].Name != "my-plugin" || !list[0].Local || !list[0].Enabled || list[0].Settings["dir"] != "docs" {
		t.Fatalf("entry = %+v", list[0])
	}

	// Save settings and read back.
	if err := ps.SaveSettings(ctx, "my-plugin", map[string]any{"dir": "adrs"}); err != nil {
		t.Fatal(err)
	}
	list, err = ps.List(ctx)
	if err != nil || list[0].Settings["dir"] != "adrs" {
		t.Fatalf("settings after save = %+v, %v", list[0].Settings, err)
	}

	// Local update with no manifest change is Current.
	up, ch, err := ps.StartUpdate(ctx, "my-plugin")
	if err != nil || up != nil || !ch.Current {
		t.Fatalf("up-to-date = %v, %+v, %v", up, ch, err)
	}

	// Local update with widened permissions asks for approval.
	v2 := `protocol: 1
name: my-plugin
settings:
  - { name: dir, type: string, default: docs }
components:
  - kind: train
    name: scout
    lifecycle: one-shot
    permissions: commands
    brief: briefs/scout.md
`
	if err := os.WriteFile(filepath.Join(srcDir, "plugin.yaml"), []byte(v2), 0o644); err != nil {
		t.Fatal(err)
	}
	up, ch, err = ps.StartUpdate(ctx, "my-plugin")
	if err != nil || up == nil || !ch.Ask {
		t.Fatalf("widened update = %v, %+v, %v", up, ch, err)
	}
	if _, err := up.Decide(true); err != nil {
		t.Fatal(err)
	}

	// Disable and remove.
	if err := ps.SetEnabled(ctx, "my-plugin", false); err != nil {
		t.Fatal(err)
	}
	list, err = ps.List(ctx)
	if err != nil || list[0].Enabled {
		t.Fatalf("after disable = %+v, %v", list, err)
	}
	if err := ps.Remove(ctx, "my-plugin"); err != nil {
		t.Fatal(err)
	}
	if list, err := ps.List(ctx); err != nil || len(list) != 0 {
		t.Fatalf("after remove = %+v, %v", list, err)
	}
}
