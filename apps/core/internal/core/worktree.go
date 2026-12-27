package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

func git(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "core.hooksPath=/dev/null", "-c", "gc.auto=0"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(trackEnv(dir), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			return "", fmt.Errorf("git %s: %s", args[0], strings.TrimSpace(string(exit.Stderr)))
		}
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	return strings.TrimSuffix(string(out), "\n"), nil
}

func repository(dir string) (string, string, error) {
	if !filepath.IsAbs(dir) {
		return "", "", errors.New("choose an absolute Git repository path")
	}
	root, err := git(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", "", err
	}
	base, err := git(root, "rev-parse", "--verify", "HEAD^{commit}")
	return root, base, err
}

func checkout(t *protocol.Track) error {
	if err := os.MkdirAll(filepath.Dir(t.Dir), 0700); err != nil {
		return err
	}
	if _, err := git(t.Repo, "branch", "--no-track", t.Branch, t.Base); err != nil {
		return err
	}
	if _, err := git(t.Repo, "worktree", "add", t.Dir, t.Branch); err != nil {
		if kept := dropUnusedBranch(t); kept != "" {
			return fmt.Errorf("%w; check %s and %s", err, t.Dir, kept)
		}
		return err
	}
	return nil
}

func checkIdentity(t *protocol.Track) error {
	info, err := os.Lstat(t.Dir)
	if err != nil || !info.IsDir() {
		return errors.New("expected the original worktree directory")
	}
	root, err := git(t.Dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	want, err := filepath.EvalSymlinks(t.Dir)
	if err != nil || root != want {
		return errors.New("worktree root has changed")
	}
	ref, err := git(t.Dir, "symbolic-ref", "-q", "HEAD")
	if err != nil || ref != "refs/heads/"+t.Branch {
		return errors.New("restore the Track branch before ending")
	}
	common, err := git(t.Dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return err
	}
	source, err := git(t.Repo, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil || source != common {
		return errors.New("source repository missing or changed")
	}
	return nil
}

// Check before stopping the agent and again after it has stopped. Git's
// own non-forced remove doesn't protect ignored files.
func checkWorktree(t *protocol.Track) error {
	if err := checkIdentity(t); err != nil {
		return err
	}
	files, err := git(t.Dir, "ls-files", "-v", "-z")
	if err != nil {
		return err
	}
	for file := range strings.SplitSeq(files, "\x00") {
		if file != "" && (file[0] == 'S' || file[0] >= 'a' && file[0] <= 'z') {
			return errors.New("cannot check changes hidden by skip-worktree or assume-unchanged")
		}
	}
	status, err := git(t.Dir, "status", "--porcelain", "--ignored", "--untracked-files=all", "--ignore-submodules=none")
	if err != nil {
		return err
	}
	if status != "" {
		return errors.New("save or move changes (including ignored files) before ending")
	}
	return nil
}

func removeWorktree(t *protocol.Track) (kept string, err error) {
	if err := checkWorktree(t); err != nil {
		return "", err
	}
	if _, err := git(t.Repo, "worktree", "remove", t.Dir); err != nil {
		return "", err
	}
	return dropUnusedBranch(t), nil
}

func dropUnusedBranch(t *protocol.Track) string {
	// Compare and delete atomically. Never discard a commit made on this branch.
	ref := "refs/heads/" + t.Branch
	trees, err := git(t.Repo, "worktree", "list", "--porcelain", "-z")
	if err != nil || strings.Contains(trees, "\x00branch "+ref+"\x00") {
		return t.Branch
	}
	if head, err := git(t.Repo, "rev-parse", "--verify", ref); err == nil && head == t.Base {
		if _, err := git(t.Repo, "update-ref", "--no-deref", "-d", ref, t.Base); err == nil {
			return ""
		}
	}
	return t.Branch
}
