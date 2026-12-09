package workspace

import (
	"context"
	"fmt"
	"os"

	"github.com/bluegardenproject/tracks/internal/git"
)

// AddPRCheckout adds a detached worktree of the repo at repoPath, at dest,
// at the head of its pull request number, with the PR's base branch
// fetched, checked out as untrusted code (no hook, filter or symlink): HEAD is the PR's head, origin/<base> its base, so
// `git diff origin/<base>...HEAD` is the change, a fork's pull request
// included (its head lives on the base repo's origin as pull/<n>/head).
// It shares the primary checkout's lock with Add, since both read
// FETCH_HEAD. When it fails, it leaves nothing at dest.
func AddPRCheckout(ctx context.Context, repoPath, dest string, number int, base string, progress func(string)) error {
	if number <= 0 || !validBranchRef(base) {
		return fmt.Errorf("pull request %d on %q isn't something to check out", number, base)
	}
	if progress == nil {
		progress = func(string) {}
	}
	defer lockPrimary(repoPath)()
	primary := git.NewPrimaryRepoClient(repoPath)
	// A crash may have left entries of worktrees that are gone.
	_ = primary.PruneWorktrees(ctx)
	ref := fmt.Sprintf("pull/%d/head", number)
	progress(fmt.Sprintf("Fetching origin/%s…", base))
	if err := primary.FetchWithRetry(ctx, "origin", base); err != nil {
		return fmt.Errorf("fetch %s: %w", base, err)
	}
	progress("Fetching " + ref + "…")
	if err := primary.FetchWithRetry(ctx, "origin", ref); err != nil {
		return fmt.Errorf("fetch %s: %w", ref, err)
	}
	progress("Checking out " + ref + "…")
	if err := primary.AddWorktreeDetachedUntrusted(ctx, dest, "FETCH_HEAD"); err != nil {
		_ = os.RemoveAll(dest)
		_ = primary.PruneWorktrees(context.WithoutCancel(ctx))
		return fmt.Errorf("check out %s: %w", ref, err)
	}
	return nil
}

// RemovePRCheckout removes the worktree AddPRCheckout made at dest, and
// whatever is left of it. A worktree that is already gone leaves only its
// entry in the repo, which is pruned.
func RemovePRCheckout(ctx context.Context, repoPath, dest string) error {
	primary := git.NewPrimaryRepoClient(repoPath)
	defer lockPrimary(repoPath)()
	var err error
	if _, statErr := os.Lstat(dest); statErr == nil {
		err = primary.RemoveWorktree(ctx, dest)
	}
	if rmErr := os.RemoveAll(dest); err == nil {
		err = rmErr
	}
	if pruneErr := primary.PruneWorktrees(ctx); err == nil {
		err = pruneErr
	}
	return err
}
