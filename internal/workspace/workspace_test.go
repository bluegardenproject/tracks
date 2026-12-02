package workspace

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/track"
)

// isolate keeps git away from the user's config and any repo the test
// runs inside.
func isolate(t *testing.T) {
	for _, k := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "Test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.com")
}

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// repo makes a primary checkout of name on main, cloned from a bare
// origin that also has the branch feat/x and the pull request ref 7.
func repo(t *testing.T, root, name string) track.Repo {
	origin := filepath.Join(root, name+".git")
	seed := filepath.Join(root, name+"-seed")
	run(t, root, "init", "-q", "--bare", "-b", "main", origin)
	run(t, root, "init", "-q", "-b", "main", seed)
	run(t, seed, "commit", "-q", "--allow-empty", "-m", "base")
	run(t, seed, "push", "-q", origin, "main")
	run(t, seed, "commit", "-q", "--allow-empty", "-m", "feature")
	run(t, seed, "push", "-q", origin, "HEAD:feat/x")
	run(t, seed, "commit", "-q", "--allow-empty", "-m", "pull request")
	run(t, seed, "push", "-q", origin, "HEAD:refs/pull/7/head")
	path := filepath.Join(root, name)
	run(t, root, "clone", "-q", origin, path)
	return track.Repo{Name: name, Path: path, Base: "main"}
}

func subject(t *testing.T, dir string) string { return run(t, dir, "log", "-1", "--format=%s") }

func noProgress(string) {}

func TestAddWork(t *testing.T) {
	isolate(t)
	root := t.TempDir()
	api := repo(t, root, "api")
	run(t, api.Path, "branch", "tracks/abc123")
	w := &Worktrees{Root: filepath.Join(root, "worktrees")}

	tr := track.Track{ID: "20260928-101500-abc123", Kind: track.Work, Repos: []track.Repo{api}}
	repos, err := w.Add(context.Background(), tr, noProgress)
	if err != nil {
		t.Fatal(err)
	}
	got := repos[0]
	if want := filepath.Join(w.Root, tr.ID, "api"); got.Worktree != want {
		t.Errorf("worktree = %s, want %s", got.Worktree, want)
	}
	if got.Branch != "tracks/abc123-2" {
		t.Errorf("branch = %s, want the -2 suffix", got.Branch)
	}
	if b := run(t, got.Worktree, "branch", "--show-current"); b != got.Branch {
		t.Errorf("worktree is on %s", b)
	}
	if s := subject(t, got.Worktree); s != "base" {
		t.Errorf("worktree starts at %q, want origin/main", s)
	}
	if b := run(t, api.Path, "branch", "--show-current"); b != "main" {
		t.Errorf("the primary checkout moved to %s", b)
	}
}

func TestAddReview(t *testing.T) {
	isolate(t)
	for _, c := range []struct{ ref, label, subject string }{
		{"feat/x", "feat/x", "feature"},
		{"https://github.com/acme/api/pull/7/files", "pr/7", "pull request"},
	} {
		root := t.TempDir()
		w := &Worktrees{Root: filepath.Join(root, "worktrees")}
		tr := track.Track{ID: "20260928-101500-def456", Kind: track.Review, ReviewRef: c.ref, Repos: []track.Repo{repo(t, root, "api")}}
		repos, err := w.Add(context.Background(), tr, noProgress)
		if err != nil {
			t.Fatal(err)
		}
		if repos[0].Branch != c.label {
			t.Errorf("%s: branch = %s, want %s", c.ref, repos[0].Branch, c.label)
		}
		if s := subject(t, repos[0].Worktree); s != c.subject {
			t.Errorf("%s: checked out %q, want %q", c.ref, s, c.subject)
		}
	}
}

func TestAddRollsBack(t *testing.T) {
	isolate(t)
	root := t.TempDir()
	api, web := repo(t, root, "api"), repo(t, root, "web")
	web.Base = "missing"
	w := &Worktrees{Root: filepath.Join(root, "worktrees")}
	tr := track.Track{ID: "20260928-101500-abc123", Kind: track.Work, Repos: []track.Repo{api, web}}

	var steps []string
	if _, err := w.Add(context.Background(), tr, func(s string) { steps = append(steps, s) }); err == nil {
		t.Fatal("Add succeeded with a missing base")
	}
	if len(steps) < 3 {
		t.Errorf("progress = %q, want the fetch and worktree steps", steps)
	}
	if _, err := os.Stat(filepath.Join(w.Root, tr.ID)); !os.IsNotExist(err) {
		t.Errorf("the track's folder is still there: %v", err)
	}
	if out := run(t, api.Path, "branch", "--list", "tracks/*"); out != "" {
		t.Errorf("the new branch is still there: %s", out)
	}
	if out := run(t, api.Path, "worktree", "list"); strings.Count(out, "\n") != 0 {
		t.Errorf("a worktree is still registered:\n%s", out)
	}
}

func TestNoWorktrees(t *testing.T) {
	w := &Worktrees{Root: t.TempDir()}
	repos := []track.Repo{{Name: "api", Path: "/nowhere"}}
	got, err := w.Add(context.Background(), track.Track{ID: "x", Kind: track.Ask, Repos: repos}, noProgress)
	if err != nil || len(got) != 1 || got[0].Worktree != "" {
		t.Fatalf("Add for ask = %v, %v", got, err)
	}
}

func TestParseReview(t *testing.T) {
	for ref, want := range map[string]Review{
		"https://github.com/acme/api/pull/42":               {"pull/42/head", "pr/42"},
		" https://github.com/acme/api/pull/42#discussion":   {"pull/42/head", "pr/42"},
		"https://www.github.com/acme/api/pull/7#discussion": {"pull/7/head", "pr/7"},
		"github.com/acme/api/pull/7":                        {"pull/7/head", "pr/7"},
		"www.github.com/acme/api/pull/7/files":              {"pull/7/head", "pr/7"},
		"feat/x":                                            {"feat/x", "feat/x"},
	} {
		if got, err := ParseReview(ref); err != nil || got != want {
			t.Errorf("ParseReview(%q) = %v, %v", ref, got, err)
		}
	}
	for _, ref := range []string{
		"",
		"https://gitlab.com/acme/api/-/merge_requests/1",
		"github.com/acme/api",
		"--upload-pack=touch /tmp/pwn",
		"-f",
		"+main",
		"HEAD:refs/heads/main",
		"feat/..bar",
		"feat/.hidden",
		"feat/x.lock",
		"feat x",
		"--flag https://github.com/acme/api/pull/7",
		"--flag github.com/acme/api/pull/7",
		"https://github.com/acme/api/pull/7evil",
	} {
		if _, err := ParseReview(ref); err == nil {
			t.Errorf("ParseReview(%q) accepted", ref)
		}
	}
}

func TestWorktreeSlashNamesAndTraversal(t *testing.T) {
	isolate(t)
	ctx := context.Background()
	root := t.TempDir()
	api := repo(t, root, "api")
	other := repo(t, root, "other")
	w := &Worktrees{Root: filepath.Join(root, "worktrees")}

	// Repos with '/' map to a safe single-segment folder without colliding.
	slashed := api
	slashed.Name = "acme/web"
	dashed := other
	dashed.Name = "acme-web"
	made, err := w.Add(ctx, track.Track{ID: "t-slash", Kind: track.Work, Repos: []track.Repo{slashed, dashed}}, noProgress)
	if err != nil {
		t.Fatalf("Add with acme/web and acme-web: %v", err)
	}
	if want := filepath.Join(w.Root, "t-slash", "acme-web"); made[0].Worktree != want {
		t.Errorf("acme/web worktree = %s, want %s", made[0].Worktree, want)
	}
	if want := filepath.Join(w.Root, "t-slash", "acme-web-2"); made[1].Worktree != want {
		t.Errorf("acme-web worktree = %s, want %s", made[1].Worktree, want)
	}
	if err := w.Remove(ctx, track.Track{ID: "t-slash", Kind: track.Work, Repos: made}); err != nil {
		t.Fatalf("Remove slashed worktrees: %v", err)
	}

	for _, bad := range []string{"../escape", "a/../b", "/abs", "a/", "a//b", `a\b`, "..", ".", ""} {
		r := api
		r.Name = bad
		tr := track.Track{ID: "t1", Kind: track.Work, Repos: []track.Repo{r}}
		if _, err := w.Add(ctx, tr, noProgress); err == nil {
			t.Errorf("Add accepted repo name %q", bad)
		}
		if _, err := w.AddRepo(ctx, "t1", r, "fix/x", noProgress); err == nil {
			t.Errorf("AddRepo accepted repo name %q", bad)
		}
	}

	outside := filepath.Join(root, "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	tr := track.Track{ID: "t1", Kind: track.Work, Repos: []track.Repo{{Name: "api", Path: api.Path, Worktree: outside}}}
	if err := w.Remove(ctx, tr); err == nil || !strings.Contains(err.Error(), "XDG_STATE_HOME") {
		t.Errorf("Remove outside Root: %v, want actionable error", err)
	}
	if err := w.RemoveWorktrees(ctx, "t1", tr.Repos); err == nil || !strings.Contains(err.Error(), "XDG_STATE_HOME") {
		t.Errorf("RemoveWorktrees outside Root: %v, want actionable error", err)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Errorf("outside folder was modified: %v", err)
	}
	// Once removed by hand, RemoveWorktrees succeeds instead of wedging cleanup.
	if err := os.Remove(outside); err != nil {
		t.Fatal(err)
	}
	if err := w.RemoveWorktrees(ctx, "t1", tr.Repos); err != nil {
		t.Errorf("RemoveWorktrees after manual removal: %v", err)
	}
	// A symlink inside Root pointing outside Root is also refused.
	escapeLink := filepath.Join(w.Root, "t1", "escape")
	if err := os.MkdirAll(filepath.Dir(escapeLink), 0o755); err != nil {
		t.Fatal(err)
	}
	outsideTarget := filepath.Join(root, "target")
	if err := os.MkdirAll(outsideTarget, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideTarget, escapeLink); err != nil {
		t.Fatal(err)
	}
	trLink := track.Track{ID: "t1", Kind: track.Work, Repos: []track.Repo{{Name: "api", Path: api.Path, Worktree: escapeLink}}}
	if err := w.RemoveWorktrees(ctx, "t1", trLink.Repos); err == nil {
		t.Error("RemoveWorktrees accepted symlink inside Root pointing outside Root")
	}
	// A dangling symlink inside Root also fails closed with the actionable error.
	danglingLink := filepath.Join(w.Root, "t1", "dangling")
	if err := os.Symlink(filepath.Join(root, "does-not-exist"), danglingLink); err != nil {
		t.Fatal(err)
	}
	trDangling := track.Track{ID: "t1", Kind: track.Work, Repos: []track.Repo{{Name: "api", Path: api.Path, Worktree: danglingLink}}}
	if err := w.RemoveWorktrees(ctx, "t1", trDangling.Repos); err == nil || !strings.Contains(err.Error(), "XDG_STATE_HOME") {
		t.Errorf("RemoveWorktrees(dangling symlink) = %v, want actionable outside-root error", err)
	}

	missingOutside := filepath.Join(root, "outside-restore")
	trRestore := track.Track{ID: "t1", Kind: track.Work, Repos: []track.Repo{{Name: "api", Path: api.Path, Base: "main", Branch: "fix/x", Worktree: missingOutside}}}
	if _, err := w.Restore(ctx, trRestore, noProgress); err == nil || !strings.Contains(err.Error(), "XDG_STATE_HOME") {
		t.Errorf("Restore outside Root: %v, want actionable error", err)
	}
}

func TestAddRepo(t *testing.T) {
	isolate(t)
	ctx := context.Background()
	root := t.TempDir()
	docs := repo(t, root, "docs")
	w := &Worktrees{Root: filepath.Join(root, "worktrees")}

	got, err := w.AddRepo(ctx, "t1", docs, "fix/rates", noProgress)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(w.Root, "t1", "docs"); got.Worktree != want || got.Branch != "fix/rates" || got.Name != "docs" {
		t.Errorf("added %+v, want docs at %s on fix/rates", got, want)
	}
	if b := run(t, got.Worktree, "branch", "--show-current"); b != "fix/rates" {
		t.Errorf("worktree is on %s", b)
	}
	if s := subject(t, got.Worktree); s != "base" {
		t.Errorf("worktree starts at %q, want origin/main", s)
	}

	other := repo(t, root, "other")
	run(t, other.Path, "branch", "fix/rates")
	if _, err := w.AddRepo(ctx, "t1", other, "fix/rates", noProgress); err == nil || err.Error() != "other already has a branch fix/rates" {
		t.Errorf("a branch the repo has: %v", err)
	}
	if _, err := os.Stat(filepath.Join(w.Root, "t1", "other")); !os.IsNotExist(err) {
		t.Errorf("a refused repo left a worktree: %v", err)
	}
}

func TestAddExistingRemoteBranch(t *testing.T) {
	isolate(t)
	ctx := context.Background()
	root := t.TempDir()
	api := repo(t, root, "api")
	// Push a feature branch to origin from a throwaway clone so primary never has it locally.
	clone := filepath.Join(root, "clone")
	run(t, root, "clone", filepath.Join(root, "api.git"), clone)
	run(t, clone, "checkout", "-b", "feat/existing-pr")
	if err := os.WriteFile(filepath.Join(clone, "pr.txt"), []byte("from pr\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, clone, "add", "pr.txt")
	run(t, clone, "commit", "-m", "pr commit")
	run(t, clone, "push", "origin", "feat/existing-pr")

	w := &Worktrees{Root: filepath.Join(root, "worktrees")}
	tr := track.Track{
		ID:   "20261202-100000-aaaaaa",
		Kind: track.Work,
		Repos: []track.Repo{
			{Name: api.Name, Path: api.Path, Base: api.Base, Branch: "feat/existing-pr"},
		},
	}
	got, err := w.Add(ctx, tr, noProgress)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Branch != "feat/existing-pr" {
		t.Fatalf("got repos = %+v", got)
	}
	if b := run(t, got[0].Worktree, "branch", "--show-current"); b != "feat/existing-pr" {
		t.Errorf("worktree branch = %q, want feat/existing-pr", b)
	}
	if s := subject(t, got[0].Worktree); s != "pr commit" {
		t.Errorf("worktree HEAD = %q, want pr commit", s)
	}
	// Pushing from the worktree updates origin/feat/existing-pr directly.
	if err := os.WriteFile(filepath.Join(got[0].Worktree, "pr2.txt"), []byte("more\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, got[0].Worktree, "add", "pr2.txt")
	run(t, got[0].Worktree, "commit", "-m", "followup")
	run(t, got[0].Worktree, "push")
	if s := run(t, filepath.Join(root, "api.git"), "log", "-1", "--format=%s", "refs/heads/feat/existing-pr"); s != "followup" {
		t.Errorf("origin branch HEAD = %q, want followup", s)
	}
}

func TestAddExistingLocalBranchDivergedAndBehind(t *testing.T) {
	isolate(t)
	ctx := context.Background()

	t.Run("diverged refused", func(t *testing.T) {
		root := t.TempDir()
		api := repo(t, root, "api")
		origin := filepath.Join(root, "api.git")

		// Create feat/div on origin with one commit, fetch it locally, then diverge both sides.
		clone := filepath.Join(root, "clone")
		run(t, root, "clone", "-q", origin, clone)
		run(t, clone, "checkout", "-q", "-b", "feat/div")
		run(t, clone, "commit", "-q", "--allow-empty", "-m", "shared")
		run(t, clone, "push", "-q", "origin", "feat/div")

		// Local primary has feat/div with 1 local-only commit (not checked out on primary).
		run(t, api.Path, "fetch", "-q", "origin", "feat/div")
		run(t, api.Path, "checkout", "-q", "-b", "feat/div", "origin/feat/div")
		run(t, api.Path, "commit", "-q", "--allow-empty", "-m", "local-only")
		run(t, api.Path, "checkout", "-q", "main")

		// Remote advances by 2 commits.
		run(t, clone, "commit", "-q", "--allow-empty", "-m", "remote-1")
		run(t, clone, "commit", "-q", "--allow-empty", "-m", "remote-2")
		run(t, clone, "push", "-q", "origin", "feat/div")

		w := &Worktrees{Root: filepath.Join(root, "worktrees")}
		tr := track.Track{
			ID:   "20261202-110000-bbbbbb",
			Kind: track.Work,
			Repos: []track.Repo{
				{Name: api.Name, Path: api.Path, Base: api.Base, Branch: "feat/div"},
			},
		}
		_, err := w.Add(ctx, tr, noProgress)
		if err == nil {
			t.Fatal("Add succeeded on diverged local branch")
		}
		for _, want := range []string{"feat/div", "diverged", "1 ahead, 2 behind"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error = %q, want substring %q", err.Error(), want)
			}
		}
		if _, statErr := os.Stat(filepath.Join(w.Root, tr.ID)); !os.IsNotExist(statErr) {
			t.Errorf("refused Add left worktree folder behind: %v", statErr)
		}
		if out := run(t, api.Path, "branch", "--list", "feat/div"); strings.TrimSpace(out) == "" {
			t.Error("pre-existing local branch feat/div was deleted")
		}
	})

	t.Run("ahead refused", func(t *testing.T) {
		root := t.TempDir()
		api := repo(t, root, "api")
		origin := filepath.Join(root, "api.git")

		clone := filepath.Join(root, "clone")
		run(t, root, "clone", "-q", origin, clone)
		run(t, clone, "checkout", "-q", "-b", "feat/ahead")
		run(t, clone, "commit", "-q", "--allow-empty", "-m", "shared")
		run(t, clone, "push", "-q", "origin", "feat/ahead")

		run(t, api.Path, "fetch", "-q", "origin", "feat/ahead")
		run(t, api.Path, "checkout", "-q", "-b", "feat/ahead", "origin/feat/ahead")
		run(t, api.Path, "commit", "-q", "--allow-empty", "-m", "local-only")
		run(t, api.Path, "checkout", "-q", "main")

		w := &Worktrees{Root: filepath.Join(root, "worktrees")}
		tr := track.Track{
			ID:   "20261202-110001-cccccc",
			Kind: track.Work,
			Repos: []track.Repo{
				{Name: api.Name, Path: api.Path, Base: api.Base, Branch: "feat/ahead"},
			},
		}
		_, err := w.Add(ctx, tr, noProgress)
		if err == nil {
			t.Fatal("Add succeeded on ahead local branch")
		}
		for _, want := range []string{"feat/ahead", "1 ahead, 0 behind"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error = %q, want substring %q", err.Error(), want)
			}
		}
	})

	t.Run("behind fast-forwards", func(t *testing.T) {
		root := t.TempDir()
		api := repo(t, root, "api")
		origin := filepath.Join(root, "api.git")

		clone := filepath.Join(root, "clone")
		run(t, root, "clone", "-q", origin, clone)
		run(t, clone, "checkout", "-q", "-b", "feat/behind")
		run(t, clone, "commit", "-q", "--allow-empty", "-m", "shared")
		run(t, clone, "push", "-q", "origin", "feat/behind")

		run(t, api.Path, "fetch", "-q", "origin", "feat/behind")
		run(t, api.Path, "branch", "feat/behind", "origin/feat/behind")

		run(t, clone, "commit", "-q", "--allow-empty", "-m", "remote-tip")
		run(t, clone, "push", "-q", "origin", "feat/behind")

		w := &Worktrees{Root: filepath.Join(root, "worktrees")}
		tr := track.Track{
			ID:   "20261202-110002-dddddd",
			Kind: track.Work,
			Repos: []track.Repo{
				{Name: api.Name, Path: api.Path, Base: api.Base, Branch: "feat/behind"},
			},
		}
		got, err := w.Add(ctx, tr, noProgress)
		if err != nil {
			t.Fatalf("Add on behind local branch: %v", err)
		}
		if s := subject(t, got[0].Worktree); s != "remote-tip" {
			t.Errorf("worktree HEAD = %q, want remote-tip", s)
		}
	})
}
