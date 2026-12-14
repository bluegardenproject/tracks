package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenReadOnlyWritesNothing(t *testing.T) {
	ctx := context.Background()
	missing := filepath.Join(t.TempDir(), "state", "tracks.db")
	if _, err := OpenReadOnly(ctx, missing); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("without a database: %v, want ErrNoDatabase", err)
	}
	if _, err := os.Stat(filepath.Dir(missing)); err == nil {
		t.Error("OpenReadOnly created the state folder")
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "tracks.db")
	writer := open(t, path)
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := OpenReadOnly(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Plugins(ctx); err != nil {
		t.Errorf("reading: %v", err)
	}
	for p, want := range map[string]os.FileMode{dir: 0o755, path: 0o644} {
		if info, err := os.Stat(p); err != nil || info.Mode().Perm() != want {
			t.Errorf("%s has mode %v, %v; want %v untouched", p, info.Mode().Perm(), err, want)
		}
	}
	if _, err := s.AddRepo(ctx, Repo{Name: "api", Path: dir, BaseBranch: "main"}); err == nil {
		t.Error("a read-only store accepted a write")
	}
	if repos, err := writer.Repos(ctx); err != nil || len(repos) != 0 {
		t.Errorf("the refused write left %v, %v behind", repos, err)
	}
}

func TestOpenReadOnlyRefusesOtherSchemas(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tracks.db")
	open(t, path).Close()
	setVersion(t, path, 99)
	if _, err := OpenReadOnly(context.Background(), path); !errors.Is(err, ErrTooNew) {
		t.Errorf("newer database: %v, want ErrTooNew", err)
	}
	setVersion(t, path, 1)
	if _, err := OpenReadOnly(context.Background(), path); !errors.Is(err, ErrOutdated) {
		t.Errorf("older database: %v, want ErrOutdated", err)
	}
}

// TestOpenReadOnlyWhileTheDaemonWrites reads a database in a folder it
// can't write to, as a sandboxed command does, while another connection
// holds it open in WAL mode, as the daemon does.
func TestOpenReadOnlyWhileTheDaemonWrites(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can write anywhere")
	}
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "tracks.db")
	daemon := open(t, path)
	if _, err := daemon.AddRepo(ctx, Repo{Name: "api", Path: dir, BaseBranch: "main"}); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o700)
	s, err := OpenReadOnly(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if repos, err := s.Repos(ctx); err != nil || len(repos) != 1 || repos[0].Name != "api" {
		t.Errorf("reading what the daemon just wrote: %+v, %v", repos, err)
	}
}
