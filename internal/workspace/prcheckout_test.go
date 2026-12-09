package workspace

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPRCheckout(t *testing.T) {
	isolate(t)
	ctx := context.Background()
	root := t.TempDir()
	api := repo(t, root, "api")
	dest := filepath.Join(root, "train", "code", "api")
	var steps []string

	if err := AddPRCheckout(ctx, api.Path, dest, 7, "main", func(s string) { steps = append(steps, s) }); err != nil {
		t.Fatal(err)
	}
	if got := subject(t, dest); got != "pull request" {
		t.Errorf("HEAD = %q, want the pull request's head", got)
	}
	if b := run(t, dest, "branch", "--show-current"); b != "" {
		t.Errorf("HEAD isn't detached: on %q", b)
	}
	if got := run(t, dest, "log", "--format=%s", "origin/main...HEAD"); got != "pull request\nfeature" {
		t.Errorf("origin/main...HEAD = %q, want the two commits after the base", got)
	}
	if len(steps) != 3 {
		t.Errorf("progress = %v", steps)
	}
	if got := run(t, api.Path, "branch", "--show-current"); got != "main" {
		t.Errorf("the primary checkout moved to %q", got)
	}

	if err := RemovePRCheckout(ctx, api.Path, dest); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Errorf("the worktree is still there: %v", err)
	}
	if got := run(t, api.Path, "worktree", "list", "--porcelain"); strings.Count(got, "worktree ") != 1 {
		t.Errorf("the repo still lists the worktree:\n%s", got)
	}
	if err := RemovePRCheckout(ctx, api.Path, dest); err != nil {
		t.Errorf("removing it twice: %v", err)
	}
}

func TestPRCheckoutFailsClean(t *testing.T) {
	isolate(t)
	ctx := context.Background()
	root := t.TempDir()
	api := repo(t, root, "api")
	for name, c := range map[string]struct {
		number int
		base   string
	}{
		"no such pull request":  {99, "main"},
		"no such base":          {7, "nope"},
		"a base that is a flag": {7, "--upload-pack=x"},
		"a number that isn't":   {0, "main"},
	} {
		dest := filepath.Join(root, "train", strings.ReplaceAll(name, " ", "-"))
		if err := AddPRCheckout(ctx, api.Path, dest, c.number, c.base, nil); err == nil {
			t.Errorf("%s: checked out", name)
		}
		if _, err := os.Stat(dest); !os.IsNotExist(err) {
			t.Errorf("%s: left %s: %v", name, dest, err)
		}
	}
	if got := run(t, api.Path, "worktree", "list", "--porcelain"); strings.Count(got, "worktree ") != 1 {
		t.Errorf("a failed checkout left a worktree entry:\n%s", got)
	}
}

func TestRemovePRCheckoutAfterItsFolderIsGone(t *testing.T) {
	isolate(t)
	ctx := context.Background()
	root := t.TempDir()
	api := repo(t, root, "api")
	dest := filepath.Join(root, "train", "code", "api")
	if err := AddPRCheckout(ctx, api.Path, dest, 7, "main", nil); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(root, "train")); err != nil {
		t.Fatal(err)
	}
	if err := RemovePRCheckout(ctx, api.Path, dest); err != nil {
		t.Fatal(err)
	}
	if got := run(t, api.Path, "worktree", "list", "--porcelain"); strings.Count(got, "worktree ") != 1 {
		t.Errorf("the entry of a worktree that is gone is still listed:\n%s", got)
	}
}

// A symlink a pull request commits lands as a plain file holding its
// target's text, so reading the worktree can't follow it out.
func TestPRCheckoutHasNoSymlinks(t *testing.T) {
	isolate(t)
	ctx := context.Background()
	root := t.TempDir()
	api := repo(t, root, "api")
	secret := filepath.Join(root, "secret.txt")
	if err := os.WriteFile(secret, []byte("hunter2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	seed := filepath.Join(root, "api-seed")
	if err := os.Symlink(secret, filepath.Join(seed, "leak")); err != nil {
		t.Fatal(err)
	}
	run(t, seed, "add", "leak")
	run(t, seed, "commit", "-q", "-m", "a link")
	run(t, seed, "push", "-q", filepath.Join(root, "api.git"), "HEAD:refs/pull/8/head")

	dest := filepath.Join(root, "train", "code", "api")
	if err := AddPRCheckout(ctx, api.Path, dest, 8, "main", nil); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Lstat(filepath.Join(dest, "leak"))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		t.Fatal("the pull request's symlink was checked out as a symlink")
	}
	got, err := os.ReadFile(filepath.Join(dest, "leak"))
	if err != nil || string(got) != secret {
		t.Errorf("leak = %q, %v; want the link's target text %q", got, err, secret)
	}
	if strings.Contains(string(got), "hunter2") {
		t.Error("the link was followed")
	}
	// The user's own checkouts are untouched by it: the setting was for
	// this one command.
	if cfg, err := os.ReadFile(filepath.Join(api.Path, ".git", "config")); err != nil || strings.Contains(string(cfg), "symlinks = false") {
		t.Errorf("core.symlinks = false was left in the repo's config (%v):\n%s", err, cfg)
	}
}
