package git

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// PrimaryRepoClient operates against a user's primary checkout (the
// repo at <repo.path>). Its method surface is deliberately tiny:
// fetch + worktree add/remove/list/prune + branch existence checks.
// There is NO method that moves the primary checkout's HEAD or
// touches its working tree, because that would yank Cursor onto a
// different branch.
type PrimaryRepoClient struct {
	// Path is the absolute path of the primary checkout.
	Path string
	// Runner shells out to git. Tests inject a fake.
	Runner Runner
}

// NewPrimaryRepoClient constructs a client rooted at path. The
// returned client uses ExecRunner with cwd=path.
func NewPrimaryRepoClient(path string) *PrimaryRepoClient {
	return &PrimaryRepoClient{
		Path:   path,
		Runner: ExecRunner{Dir: path},
	}
}

// Fetch runs `git fetch --no-tags -- <remote> <ref>`. This is safe for
// the primary checkout: it only writes under .git/refs/remotes/ and
// .git/objects/, never touching HEAD or the working tree. Refspecs with
// ':' are refused so Fetch can never overwrite local branches.
func (c *PrimaryRepoClient) Fetch(ctx context.Context, remote, ref string) error {
	if remote == "" || strings.HasPrefix(remote, "-") {
		return fmt.Errorf("Fetch: invalid remote %q", remote)
	}
	if ref == "" || strings.HasPrefix(ref, "-") || strings.Contains(ref, ":") {
		return fmt.Errorf("Fetch: invalid ref %q", ref)
	}
	_, _, err := c.Runner.Run(ctx, "fetch", "--no-tags", "--", remote, ref)
	return err
}

// FetchWithRetry is Fetch with a couple of retries on transient network
// errors (a connection dropping / DNS not yet back right after the
// machine reconnects). Non-network errors — a bad ref, auth failure —
// return immediately so genuine problems stay loud.
func (c *PrimaryRepoClient) FetchWithRetry(ctx context.Context, remote, ref string) error {
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		if err := c.Fetch(ctx, remote, ref); err == nil {
			return nil
		} else {
			lastErr = err
			if !isTransientNetwork(err) {
				return err
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(attempt) * 500 * time.Millisecond):
		}
	}
	return fmt.Errorf("fetch %s %s after 3 attempts: %w", remote, ref, lastErr)
}

// AddWorktree creates a new worktree at path on a new branch
// branchName, starting from start (a ref like "origin/develop").
//
// This is the central worktree-creation operation in `tracks`. It
// runs:
//
//	git worktree add -b <branchName> -- <path> <start>
//
// which creates the branch and the worktree in one step. The new
// branch does NOT shadow the primary's HEAD.
//
// If the branch already exists in any worktree, git refuses; the
// caller should pick a different name (typically by appending
// -<n>).
func (c *PrimaryRepoClient) AddWorktree(ctx context.Context, path, branchName, start string) error {
	if path == "" || branchName == "" || start == "" {
		return errors.New("AddWorktree: path/branchName/start required")
	}
	if strings.HasPrefix(branchName, "-") || strings.HasPrefix(start, "-") {
		return fmt.Errorf("AddWorktree: invalid ref (%q, %q)", branchName, start)
	}
	_, _, err := c.Runner.Run(ctx, "worktree", "add", "-b", branchName, "--", path, start)
	return err
}

// AddWorktreeDetached creates a worktree at path on a detached HEAD
// pointing at start (a ref like "FETCH_HEAD" or "origin/feat/x"). No
// branch is created, so the same commit can be checked out here while
// living in another worktree — exactly what a read-only review wants.
//
// It runs:
//
//	git worktree add --detach -- <path> <start>
func (c *PrimaryRepoClient) AddWorktreeDetached(ctx context.Context, path, start string) error {
	if path == "" || start == "" {
		return errors.New("AddWorktreeDetached: path/start required")
	}
	if strings.HasPrefix(start, "-") {
		return fmt.Errorf("AddWorktreeDetached: invalid start %q", start)
	}
	_, _, err := c.Runner.Run(ctx, "worktree", "add", "--detach", "--", path, start)
	return err
}

// emptyTree is git's empty tree, which as the attribute source leaves a
// checkout with no attributes to pick a filter by.
const emptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

// AddWorktreeDetachedUntrusted is AddWorktreeDetached for code that isn't
// the user's, which the checkout itself must not give anything to run:
//   - symlinks are checked out as plain files holding their target text
//     (core.symlinks=false), so a link committed to point outside the
//     worktree can't be followed when something reads it;
//   - no hook runs (core.hooksPath=/dev/null: a repo that keeps its hooks
//     in the tree, as husky does, would run the pull request's own) and
//     no file system monitor does;
//   - the attributes come from the empty tree (--attr-source, git 2.40),
//     so the pull request's .gitattributes can't name a smudge filter.
//
// It runs:
//
//	git --attr-source=<empty tree> -c core.symlinks=false -c core.hooksPath=/dev/null
//	    -c core.fsmonitor=false -c core.attributesFile=/dev/null
//	    worktree add --detach -- <path> <start>
func (c *PrimaryRepoClient) AddWorktreeDetachedUntrusted(ctx context.Context, path, start string) error {
	if path == "" || start == "" {
		return errors.New("AddWorktreeDetachedUntrusted: path/start required")
	}
	if strings.HasPrefix(start, "-") {
		return fmt.Errorf("AddWorktreeDetachedUntrusted: invalid start %q", start)
	}
	_, _, err := c.Runner.Run(ctx, "--attr-source="+emptyTree,
		"-c", "core.symlinks=false", "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "core.attributesFile=/dev/null",
		"worktree", "add", "--detach", "--", path, start)
	return err
}

// CheckoutWorktree adds a worktree at path on an existing local branch.
// Use when re-attaching a branch that already exists (e.g. resuming a
// finished track whose worktree was removed by Done). Unlike AddWorktree it
// does NOT pass -b, so git checks out the branch rather than creating it.
// It runs:
//
//	git worktree add -- <path> <branchName>
func (c *PrimaryRepoClient) CheckoutWorktree(ctx context.Context, path, branchName string) error {
	if path == "" || branchName == "" {
		return errors.New("CheckoutWorktree: path and branchName required")
	}
	if strings.HasPrefix(branchName, "-") {
		return fmt.Errorf("CheckoutWorktree: invalid branch %q", branchName)
	}
	_, _, err := c.Runner.Run(ctx, "worktree", "add", "--", path, branchName)
	return err
}

// RemoveWorktree removes the worktree at path. --force is used so a
// worktree with uncommitted changes can still be cleaned up at track
// end. The associated branch is NOT deleted (see plan §"Branch
// cleanup": tracks intentionally keeps branches around so the user
// can revisit them).
func (c *PrimaryRepoClient) RemoveWorktree(ctx context.Context, path string) error {
	if path == "" {
		return errors.New("RemoveWorktree: path required")
	}
	_, _, err := c.Runner.Run(ctx, "worktree", "remove", "--force", "--", path)
	return err
}

// PruneWorktrees runs `git worktree prune`, which removes worktree
// administrative entries (under .git/worktrees/) whose checkout
// directory no longer exists. Used by `tracks gc`.
func (c *PrimaryRepoClient) PruneWorktrees(ctx context.Context) error {
	_, _, err := c.Runner.Run(ctx, "worktree", "prune")
	return err
}

// Worktree describes one entry from `git worktree list --porcelain`.
type Worktree struct {
	// Path is the absolute filesystem path of the worktree's
	// checkout root.
	Path string
	// HEAD is the commit SHA at the worktree's HEAD.
	HEAD string
	// Branch is the local branch name (without "refs/heads/")
	// checked out in the worktree, or empty if detached.
	Branch string
	// Detached is true when the worktree is on a detached HEAD.
	Detached bool
}

// ListWorktrees parses `git worktree list --porcelain`.
//
// Output format is documented in git-worktree(1): an empty-line
// separated list of records, each line being "key value" or a bare
// keyword like "detached".
func (c *PrimaryRepoClient) ListWorktrees(ctx context.Context) ([]Worktree, error) {
	out, _, err := c.Runner.Run(ctx, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	var (
		out2    []Worktree
		current Worktree
		flushed = true
	)
	flush := func() {
		if !flushed {
			out2 = append(out2, current)
		}
		current = Worktree{}
		flushed = true
	}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line == "" {
			flush()
			continue
		}
		switch {
		case strings.HasPrefix(line, "worktree "):
			flush()
			current.Path = strings.TrimPrefix(line, "worktree ")
			flushed = false
		case strings.HasPrefix(line, "HEAD "):
			current.HEAD = strings.TrimPrefix(line, "HEAD ")
		case strings.HasPrefix(line, "branch "):
			current.Branch = strings.TrimPrefix(strings.TrimPrefix(line, "branch "), "refs/heads/")
		case line == "detached":
			current.Detached = true
		}
	}
	flush()
	return out2, nil
}

// BranchExists reports whether refs/heads/<name> exists locally.
// Uses `show-ref --verify --quiet` so a missing branch returns
// (false, nil), not an error.
func (c *PrimaryRepoClient) BranchExists(ctx context.Context, name string) (bool, error) {
	if name == "" || strings.HasPrefix(name, "-") {
		return false, fmt.Errorf("BranchExists: invalid branch %q", name)
	}
	_, _, err := c.Runner.Run(ctx, "show-ref", "--verify", "--quiet", "--", "refs/heads/"+name)
	if err == nil {
		return true, nil
	}
	if ExitErrorOf(err) == 1 {
		return false, nil
	}
	return false, err
}

// CurrentBranch returns the branch currently checked out at the
// primary. Used for sanity checks ("we never moved Cursor's branch")
// and for surfacing "primary is on X" in the dashboard.
func (c *PrimaryRepoClient) CurrentBranch(ctx context.Context) (string, error) {
	out, _, err := c.Runner.Run(ctx, "branch", "--show-current")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// DeleteBranch removes a local branch with -D (force, even if not
// merged). `tracks gc --branches` uses this; the default cleanup
// path (`tracks done`) does NOT delete branches.
func (c *PrimaryRepoClient) DeleteBranch(ctx context.Context, name string) error {
	if name == "" || strings.HasPrefix(name, "-") {
		return errors.New("DeleteBranch: valid name required")
	}
	_, _, err := c.Runner.Run(ctx, "branch", "-D", "--", name)
	return err
}

// AddWorktreeWithRetry calls AddWorktree, retrying on transient
// failures (most commonly an index.lock contention with a Cursor
// operation racing us). Backs off 500ms × attempt, up to 3 attempts
// total, before returning the last error.
func (c *PrimaryRepoClient) AddWorktreeWithRetry(ctx context.Context, path, branchName, start string) error {
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		if err := c.AddWorktree(ctx, path, branchName, start); err == nil {
			return nil
		} else {
			lastErr = err
			if !isTransient(err) {
				return err
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(attempt) * 500 * time.Millisecond):
		}
	}
	return fmt.Errorf("AddWorktree after 3 attempts: %w", lastErr)
}

// isTransient identifies error messages we expect can succeed if
// retried. We deliberately keep this narrow to avoid masking real
// bugs.
func isTransient(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "index.lock") ||
		strings.Contains(msg, "cannot lock ref") ||
		strings.Contains(msg, "fatal: Unable to create")
}

// isTransientNetwork identifies fetch/clone errors that are worth
// retrying because they usually reflect a momentary connectivity gap
// (e.g. the machine just came back online) rather than a real problem.
func isTransientNetwork(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, needle := range []string{
		"could not resolve host",
		"temporary failure in name resolution",
		"could not read from remote repository",
		"the remote end hung up unexpectedly",
		"unable to access",
		"failed to connect",
		"connection reset",
		"connection refused",
		"connection timed out",
		"operation timed out",
		"timed out",
		"network is unreachable",
		"early eof",
		"ssl_error",
		"gnutls_handshake",
	} {
		if strings.Contains(msg, needle) {
			return true
		}
	}
	return false
}

// Origin is the URL of the primary's origin remote, read from its
// config: nothing is fetched and HEAD doesn't move.
func (c *PrimaryRepoClient) Origin(ctx context.Context) (string, error) {
	out, _, err := c.Runner.Run(ctx, "remote", "get-url", "origin")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// AheadBehind counts commits reachable only from left (ahead) and
// only from right (behind), without touching HEAD or the working tree.
func (c *PrimaryRepoClient) AheadBehind(ctx context.Context, left, right string) (ahead, behind int, err error) {
	if left == "" || right == "" || strings.HasPrefix(left, "-") || strings.HasPrefix(right, "-") ||
		strings.Contains(left, "..") || strings.Contains(right, "..") {
		return 0, 0, fmt.Errorf("AheadBehind: invalid refs (%q, %q)", left, right)
	}
	out, _, err := c.Runner.Run(ctx, "rev-list", "--left-right", "--count", "--end-of-options", left+"..."+right, "--")
	if err != nil {
		return 0, 0, err
	}
	fields := strings.Fields(out)
	if len(fields) != 2 {
		return 0, 0, fmt.Errorf("AheadBehind: unexpected rev-list output %q", strings.TrimSpace(out))
	}
	ahead, err = strconv.Atoi(fields[0])
	if err != nil {
		return 0, 0, fmt.Errorf("AheadBehind: parse ahead %q: %w", fields[0], err)
	}
	behind, err = strconv.Atoi(fields[1])
	if err != nil {
		return 0, 0, fmt.Errorf("AheadBehind: parse behind %q: %w", fields[1], err)
	}
	return ahead, behind, nil
}
