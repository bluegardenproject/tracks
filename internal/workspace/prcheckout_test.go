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
