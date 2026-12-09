package tracks

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/gitgate"
	"github.com/bluegardenproject/tracks/internal/golden"
	"github.com/bluegardenproject/tracks/internal/hooks"
	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/track"
)

const gitTrainManifestYAML = `protocol: 1.5
name: reviewing
engines: [claude]
components:
  - kind: train
    name: inspect
    lifecycle: one-shot
    permissions: read
    git: %s
    brief: briefs/investigate.md
    defaults: { engine: claude, model: sonnet }
    relay:
      sends: [report]
      reads: true
`

// runGit runs git in dir, with no config of the user's, and returns its
// output.
func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git isn't installed")
	}
	c := exec.Command("git", append([]string{"-c", "user.email=a@example.com", "-c", "user.name=a", "-c", "commit.gpgsign=false"}, args...)...)
	c.Dir = dir
	c.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "TMPDIR=" + os.TempDir(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null"}
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// prFixture is a track on api and web with a plugin train that reads git
// at level, and the repo acme/widgets on the Repositories tab, whose
// pull request 7 is the commit on its branch feature.
type prFixture struct {
	*fixture
	panes    *fakeReviewers
	repo     string
	head     string
	calls    []string
	checkout error
	github   *fakeGitHub
	gh       string // the gh the train's wrapper runs
}

func newPRFixture(t *testing.T, level string) *prFixture {
	t.Helper()
	ctx := context.Background()
	f, panes, _, _ := twoTargets(t, "claude")
	repo := t.TempDir()
	runGit(t, repo, "init", "-q", "-b", "main", ".")
	runGit(t, repo, "remote", "add", "origin", "https://github.com/acme/widgets.git")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-q", "-m", "one")
	runGit(t, repo, "checkout", "-q", "-b", "feature")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("two\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "commit", "-q", "-am", "two")
	runGit(t, repo, "checkout", "-q", "main")
	if _, err := f.store.AddRepo(ctx, store.Repo{Name: "widgets", Path: repo, BaseBranch: "main"}); err != nil {
		t.Fatal(err)
	}
	ghDir := t.TempDir()
	gh := filepath.Join(ghDir, "gh")
	if err := os.WriteFile(gh, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", ghDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	pf := &prFixture{gh: gh, fixture: f, panes: panes, repo: repo, head: runGit(t, repo, "rev-parse", "feature"), github: &fakeGitHub{base: "main"}}
	f.svc.GitHub = pf.github
	f.svc.GitVersion = func(context.Context) (string, error) { return "git version 2.50.0", nil }
	f.svc.ListMCP = func(context.Context, string) ([]agents.MCPServer, error) { return nil, nil }
	// Fetching from GitHub is what a real checkout does; the test's
	// repo has no GitHub to fetch from, so its branch stands in for the
	// pull request's head, in a real worktree.
	f.svc.CheckoutPR = func(_ context.Context, repoPath, dest string, number int, base string, _ func(string)) error {
		pf.calls = append(pf.calls, fmt.Sprintf("%t %d %s", filepath.Base(repoPath) == filepath.Base(repo), number, base))
		if pf.checkout != nil {
			return pf.checkout
		}
		runGit(t, repoPath, "worktree", "add", "--detach", dest, "feature")
		return nil
	}
	installTestPlugin(t, f, fmt.Sprintf(gitTrainManifestYAML, level), "Brief.", true)
	return pf
}

func (pf *prFixture) trainFolders(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(pf.svc.trainsDir("r"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func (pf *prFixture) worktrees(t *testing.T) string {
	t.Helper()
	return runGit(t, pf.repo, "worktree", "list", "--porcelain")
}

const prLink = "https://github.com/acme/widgets/pull/7"

func TestStartTrainOnAPullRequest(t *testing.T) {
	ctx := context.Background()
	pf := newPRFixture(t, "pr")
	started, err := pf.svc.StartTrain(ctx, TrainStartRequest{ID: "r", Kind: "reviewing/inspect", Task: "Review it", PR: " " + prLink + " "})
	if err != nil {
		t.Fatal(err)
	}
	folder := pf.svc.trainDir("r", started.Handle)
	code := filepath.Join(folder, "code", "widgets")

	// It runs in the one empty folder all such trains share: not the checkout (what the
	// pull request holds, .claude and CLAUDE.md, never loads) and not the
	// track's repo (whose .env a pull request's text could ask for).
	tr, err := pf.store.Track(ctx, "r")
	if err != nil {
		t.Fatal(err)
	}
	cwd := filepath.Join(pf.svc.HooksDir, "empty-cwd")
	if len(pf.panes.specs) != 1 || pf.panes.specs[0].Dir != cwd {
		t.Fatalf("specs %+v; want one in %s", pf.panes.specs, cwd)
	}
	if entries, err := os.ReadDir(cwd); err != nil || len(entries) != 0 {
		t.Errorf("its working directory holds %v, %v", entries, err)
	}
	if fi, err := os.Stat(cwd); err != nil || fi.Mode().Perm() != 0o500 {
		t.Errorf("its working directory's mode: %v, %v; want read-only", fi, err)
	}
	if err := os.WriteFile(filepath.Join(cwd, "x"), nil, 0o600); err == nil && os.Geteuid() != 0 {
		t.Error("its working directory can be written to")
	}
	if cwd == trainWorkdir(tr) {
		t.Fatal("test proves nothing: the track's repo is the train's folder")
	}
	// Its checkout is the head, with the PR's base fetched.
	if got := runGit(t, code, "rev-parse", "HEAD"); got != pf.head {
		t.Errorf("HEAD = %s, want the pull request's head %s", got, pf.head)
	}
	if len(pf.calls) != 1 || pf.calls[0] != "true 7 main" {
		t.Errorf("checkout calls %v, want one for #7 on main", pf.calls)
	}
	if !strings.Contains(pf.worktrees(t), code) {
		t.Errorf("the repo doesn't list the worktree:\n%s", pf.worktrees(t))
	}
	if sess, err := loadSession(folder); err != nil || sess.Workspace != cwd {
		t.Errorf("session workspace %q, %v; want %s", sess.Workspace, err, cwd)
	}

	// It has Bash, behind the gate, in an environment that holds it.
	cmd := pf.panes.specs[0].Process.Command
	gitDir := runGit(t, code, "rev-parse", "--absolute-git-dir")
	for _, want := range []string{"--tools", "Read,Grep,Glob,ToolSearch,Bash", `--setting-sources '\''user'\''`, "GIT_ATTR_SOURCE=" + gitgate.EmptyTree, "GIT_CONFIG_GLOBAL=/dev/null",
		"unset GH_REPO", "GIT_NO_LAZY_FETCH=1", "GIT_CONFIG_KEY_8=gpg.program", "GIT_DIR=" + gitDir, "GIT_WORK_TREE=" + code, "export PATH=" + filepath.Join(folder, "bin") + `:"$PATH"`} {
		if !strings.Contains(cmd, want) {
			t.Errorf("command lacks %q:\n%s", want, cmd)
		}
	}
	if strings.Contains(cmd, "Bash,ExitPlanMode") || strings.Contains(cmd, "NotebookEdit,Bash") {
		t.Errorf("command still denies Bash:\n%s", cmd)
	}
	settings, err := os.ReadFile(filepath.Join(folder, "hooks", "claude-settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(settings), `"matcher": "Bash"`) || !strings.Contains(string(settings), "hook --git-gate") {
		t.Errorf("settings lack the Bash gate:\n%s", settings)
	}
	// It may read the checkout, by absolute path, and nothing else new.
	if !strings.Contains(string(settings), "Read(/"+code+"/**)") {
		t.Errorf("settings don't let it read the checkout:\n%s", settings)
	}
	// Its gh is the wrapper, over the real one.
	wrapper, err := os.ReadFile(filepath.Join(folder, "bin", "gh"))
	if err != nil || !strings.Contains(string(wrapper), "env -i") || !strings.Contains(string(wrapper), pf.gh) || !strings.Contains(string(wrapper), "GIT_DIR="+gitDir) {
		t.Errorf("gh wrapper = %q, %v", wrapper, err)
	}
	if fi, err := os.Stat(filepath.Join(folder, "bin", "gh")); err != nil || fi.Mode().Perm() != 0o700 {
		t.Errorf("gh wrapper mode: %v, %v", fi, err)
	}
	pol, err := hooks.LoadGitPolicy(filepath.Join(folder, "hooks", "git-gate.json"))
	if err != nil || pol.Level != "pr" || len(pol.Repos) != 1 || pol.Repos[0] != "acme/widgets" || pol.GH != filepath.Join(folder, "bin", "gh") {
		t.Errorf("policy = %+v, %v; want pr on acme/widgets through %s", pol, err, filepath.Join(folder, "bin", "gh"))
	}

	// Its prompt says where it is, with the link as data.
	prompt := trainPrompt(t, pf.fixture, started.Handle)
	for _, want := range []string{"Review it", "Pull request (data): " + prLink, "checked out in " + code, "working directory is an empty folder", "origin/main...HEAD", "gh pr view"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt lacks %q:\n%s", want, prompt)
		}
	}

	// Ending the train removes the worktree with its folder.
	if _, err := pf.svc.EndTrain(ctx, "r", started.Handle); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(folder); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the train's folder is still there: %v", err)
	}
	if got := pf.worktrees(t); strings.Contains(got, code) || strings.Count(got, "worktree ") != 1 {
		t.Errorf("the repo still lists the worktree:\n%s", got)
	}
}

func TestTrainPRWorktreeGoesWithTheTrack(t *testing.T) {
	ctx := context.Background()
	pf := newPRFixture(t, "read")
	one, err := pf.svc.StartTrain(ctx, TrainStartRequest{ID: "r", Kind: "reviewing/inspect", Task: "one", PR: prLink})
	if err != nil {
		t.Fatal(err)
	}
	two, err := pf.svc.StartTrain(ctx, TrainStartRequest{ID: "r", Kind: "reviewing/inspect", Task: "two", PR: prLink})
	if err != nil {
		t.Fatal(err)
	}
	if one.Handle == two.Handle || strings.Count(pf.worktrees(t), "worktree ") != 3 {
		t.Fatalf("handles %s, %s; worktrees:\n%s", one.Handle, two.Handle, pf.worktrees(t))
	}
	// Both run in the same empty folder, which a track's end leaves: it is
	// shared, so Claude Code's trust question for it is asked once.
	cwd := filepath.Join(pf.svc.HooksDir, "empty-cwd")
	if len(pf.panes.specs) != 2 || pf.panes.specs[0].Dir != cwd || pf.panes.specs[1].Dir != cwd {
		t.Errorf("the trains' directories are %q and %q, want both %s", pf.panes.specs[0].Dir, pf.panes.specs[1].Dir, cwd)
	}
	pol, err := hooks.LoadGitPolicy(filepath.Join(pf.svc.trainDir("r", one.Handle), "hooks", "git-gate.json"))
	if err != nil || pol.Level != "read" {
		t.Errorf("policy = %+v, %v", pol, err)
	}
	if err := pf.svc.dropReview(ctx, "r", "its track ended"); err != nil {
		t.Fatal(err)
	}
	if got := pf.trainFolders(t); len(got) != 0 {
		t.Errorf("train folders after the track ended: %v", got)
	}
	if got := pf.worktrees(t); strings.Count(got, "worktree ") != 1 {
		t.Errorf("worktrees after the track ended:\n%s", got)
	}
	if entries, err := os.ReadDir(cwd); err != nil || len(entries) != 0 {
		t.Errorf("the shared folder after the track ended: %v, %v", entries, err)
	}
}

func TestEmptyCwdRefusesAFolderThatHoldsSomething(t *testing.T) {
	pf := newPRFixture(t, "read")
	dir, err := pf.svc.emptyCwd()
	if err != nil {
		t.Fatal(err)
	}
	if again, err := pf.svc.emptyCwd(); err != nil || again != dir {
		t.Fatalf("second call: %q, %v", again, err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if err := os.WriteFile(filepath.Join(dir, "stray.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := pf.svc.StartTrain(context.Background(), TrainStartRequest{ID: "r", Kind: "reviewing/inspect", Task: "x", PR: prLink}); err == nil || !strings.Contains(err.Error(), "should be empty") {
		t.Errorf("err = %v", err)
	}
	if got := pf.trainFolders(t); len(got) != 0 {
		t.Errorf("folders %v", got)
	}
}

func TestStartTrainOnAPullRequestFailsClean(t *testing.T) {
	ctx := context.Background()
	t.Run("the repo isn't on the Repositories tab", func(t *testing.T) {
		pf := newPRFixture(t, "pr")
		_, err := pf.svc.StartTrain(ctx, TrainStartRequest{ID: "r", Kind: "reviewing/inspect", Task: "x", PR: "https://github.com/other/thing/pull/1"})
		var p Problem
		if !errors.As(err, &p) || !strings.Contains(err.Error(), "No repo on the Repositories tab has other/thing as its origin: add it there first.") {
			t.Fatalf("err = %v", err)
		}
		if len(pf.calls) != 0 || len(pf.trainFolders(t)) != 0 || len(pf.panes.specs) != 0 {
			t.Errorf("a refused train left calls %v, folders %v, panes %d", pf.calls, pf.trainFolders(t), len(pf.panes.specs))
		}
	})
	t.Run("not a pull request link", func(t *testing.T) {
		pf := newPRFixture(t, "pr")
		for _, link := range []string{"main", "https://github.com/acme/widgets", "https://example.com/acme/widgets/pull/7"} {
			if _, err := pf.svc.StartTrain(ctx, TrainStartRequest{ID: "r", Kind: "reviewing/inspect", Task: "x", PR: link}); err == nil || !strings.Contains(err.Error(), "isn't a GitHub pull request link") {
				t.Errorf("%q: err = %v", link, err)
			}
		}
		if len(pf.calls) != 0 || len(pf.trainFolders(t)) != 0 {
			t.Errorf("calls %v, folders %v", pf.calls, pf.trainFolders(t))
		}
	})
	t.Run("GitHub can't say the base", func(t *testing.T) {
		pf := newPRFixture(t, "pr")
		pf.github.baseErr = errors.New("HTTP 404")
		if _, err := pf.svc.StartTrain(ctx, TrainStartRequest{ID: "r", Kind: "reviewing/inspect", Task: "x", PR: prLink}); err == nil || !strings.Contains(err.Error(), "Can't read "+prLink) {
			t.Errorf("err = %v", err)
		}
		if len(pf.calls) != 0 || len(pf.trainFolders(t)) != 0 {
			t.Errorf("calls %v, folders %v", pf.calls, pf.trainFolders(t))
		}
	})
	t.Run("the fetch fails", func(t *testing.T) {
		pf := newPRFixture(t, "pr")
		pf.checkout = errors.New("fetch pull/7/head: couldn't find remote ref")
		if _, err := pf.svc.StartTrain(ctx, TrainStartRequest{ID: "r", Kind: "reviewing/inspect", Task: "x", PR: prLink}); err == nil ||
			!strings.Contains(err.Error(), "Can't check out "+prLink) || !strings.Contains(err.Error(), "couldn't find remote ref") {
			t.Errorf("err = %v", err)
		}
		if got := pf.trainFolders(t); len(got) != 0 {
			t.Errorf("folders %v", got)
		}
	})
	t.Run("gh isn't installed", func(t *testing.T) {
		pf := newPRFixture(t, "pr")
		onlyGit := t.TempDir()
		realGit, err := exec.LookPath("git")
		if err != nil {
			t.Skip("git isn't installed")
		}
		if err := os.Symlink(realGit, filepath.Join(onlyGit, "git")); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", onlyGit)
		if _, err := pf.svc.StartTrain(ctx, TrainStartRequest{ID: "r", Kind: "reviewing/inspect", Task: "x", PR: prLink}); err == nil || !strings.Contains(err.Error(), "git: pr needs GitHub's gh") {
			t.Errorf("err = %v", err)
		}
		if len(pf.calls) != 0 || len(pf.trainFolders(t)) != 0 {
			t.Errorf("calls %v, folders %v", pf.calls, pf.trainFolders(t))
		}
	})
	t.Run("the track ends during the fetch", func(t *testing.T) {
		pf := newPRFixture(t, "pr")
		fetch := pf.svc.CheckoutPR
		pf.svc.CheckoutPR = func(c context.Context, repoPath, dest string, n int, base string, progress func(string)) error {
			if err := fetch(c, repoPath, dest, n, base, progress); err != nil {
				return err
			}
			tr, err := pf.store.Track(c, "r")
			if err != nil {
				return err
			}
			tr.ClosedAt = time.Now()
			return pf.store.SetState(c, "r", tr.State)
		}
		if _, err := pf.svc.StartTrain(ctx, TrainStartRequest{ID: "r", Kind: "reviewing/inspect", Task: "x", PR: prLink}); err == nil || !strings.Contains(err.Error(), "ended while its pull request was fetched") {
			t.Fatalf("err = %v", err)
		}
		if got := pf.trainFolders(t); len(got) != 0 || len(pf.panes.specs) != 0 {
			t.Errorf("folders %v, panes %d", got, len(pf.panes.specs))
		}
		if got := pf.worktrees(t); strings.Count(got, "worktree ") != 1 {
			t.Errorf("the worktree is still listed:\n%s", got)
		}
	})
	t.Run("the pane doesn't open", func(t *testing.T) {
		pf := newPRFixture(t, "pr")
		pf.panes.openErr = errors.New("tmux is gone")
		if _, err := pf.svc.StartTrain(ctx, TrainStartRequest{ID: "r", Kind: "reviewing/inspect", Task: "x", PR: prLink}); err == nil {
			t.Fatal("started")
		}
		if got := pf.trainFolders(t); len(got) != 0 {
			t.Errorf("folders %v", got)
		}
		if got := pf.worktrees(t); strings.Count(got, "worktree ") != 1 {
			t.Errorf("the worktree of a train that didn't open is still there:\n%s", got)
		}
	})
}

func TestStartTrainWithGitButNoPullRequest(t *testing.T) {
	ctx := context.Background()
	pf := newPRFixture(t, "read")
	started, err := pf.svc.StartTrain(ctx, TrainStartRequest{ID: "r", Kind: "reviewing/inspect", Task: "look around"})
	if err != nil {
		t.Fatal(err)
	}
	spec := pf.panes.specs[0]
	tr, err := pf.store.Track(ctx, "r")
	if err != nil {
		t.Fatal(err)
	}
	if spec.Dir != trainWorkdir(tr) {
		t.Errorf("a train without a pull request runs in %s, want the track's repo %s", spec.Dir, trainWorkdir(tr))
	}
	if _, err := os.Stat(filepath.Join(pf.svc.trainDir("r", started.Handle), "bin")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a train that may not run gh got a wrapper: %v", err)
	}
	if _, err := os.Stat(filepath.Join(pf.svc.trainDir("r", started.Handle), "code")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a train without a pull request got a checkout: %v", err)
	}
	if !strings.Contains(spec.Process.Command, "Read,Grep,Glob,ToolSearch,Bash") || len(pf.calls) != 0 {
		t.Errorf("command %s, calls %v", spec.Process.Command, pf.calls)
	}
	if strings.Contains(trainPrompt(t, pf.fixture, started.Handle), "Pull request (data)") {
		t.Error("the prompt speaks of a pull request")
	}
}

func TestStartTrainWithoutGitHasNoShell(t *testing.T) {
	ctx := context.Background()
	f, panes, _, _ := twoTargets(t, "claude")
	installTestPlugin(t, f, datadogManifestYAML, "Brief.", true)
	f.svc.ListMCP = func(context.Context, string) ([]agents.MCPServer, error) {
		return []agents.MCPServer{{Name: "claude.ai Datadog", Status: "✔ Connected", State: agents.MCPReady}}, nil
	}
	started, err := f.svc.StartTrain(ctx, TrainStartRequest{ID: "r", Kind: "datadog/investigate", Task: "x"})
	if err != nil {
		t.Fatal(err)
	}
	cmd := panes.specs[0].Process.Command
	if !strings.Contains(cmd, "'Read,Grep,Glob,ToolSearch'") || strings.Contains(cmd, "GIT_ATTR_SOURCE") {
		t.Errorf("command:\n%s", cmd)
	}
	for _, name := range []string{"git-gate.json"} {
		if _, err := os.Stat(filepath.Join(f.svc.trainDir("r", started.Handle), "hooks", name)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s written for a train without git: %v", name, err)
		}
	}
	// A pull request still gives it the code to read.
	if _, err := f.svc.StartTrain(ctx, TrainStartRequest{ID: "r", Kind: "datadog/investigate", Task: "x", PR: "main"}); err == nil {
		t.Error("a bad link started")
	}
}

func TestStartTrainWithGitNeedsANewEnoughGit(t *testing.T) {
	ctx := context.Background()
	pf := newPRFixture(t, "read")
	for _, v := range []string{"git version 2.39.5", "git version 1.9.1", "banana"} {
		pf.svc.GitVersion = func(context.Context) (string, error) { return v, nil }
		if _, err := pf.svc.StartTrain(ctx, TrainStartRequest{ID: "r", Kind: "reviewing/inspect", Task: "x"}); err == nil {
			t.Errorf("%q started", v)
		}
	}
	if got := pf.trainFolders(t); len(got) != 0 {
		t.Errorf("folders %v", got)
	}
	for _, v := range []string{"git version 2.40.0", "git version 2.56.0 (Apple Git-155)", "git version 3.0.1"} {
		pf.svc.GitVersion = func(context.Context) (string, error) { return v, nil }
		if _, err := pf.svc.StartTrain(ctx, TrainStartRequest{ID: "r", Kind: "reviewing/inspect", Task: "x"}); err != nil {
			t.Errorf("%q refused: %v", v, err)
		}
	}
}

func TestTrainPRPromptGolden(t *testing.T) {
	p := trainPR{PR: track.PR{URL: prLink, Repo: "acme/widgets", Number: 7}, Repo: store.Repo{Name: "widgets"}, Base: "main"}
	for _, level := range []string{"", "read", "pr"} {
		name := "train-pr-" + level
		if level == "" {
			name = "train-pr-none"
		}
		golden.Check(t, filepath.Join("testdata", name+".golden"), trainPRPrompt(p, "/state/trains/inspect-1/code/widgets", level))
	}
}

func TestPRCheckoutEnvReadsTheGitFile(t *testing.T) {
	dir := t.TempDir()
	gitDir := filepath.Join(dir, "..", filepath.Base(dir)+"-git")
	if err := os.MkdirAll(gitDir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(gitDir) })
	for name, line := range map[string]string{
		"absolute": "gitdir: " + gitDir,
		"relative": "gitdir: ../" + filepath.Base(dir) + "-git",
	} {
		if err := os.WriteFile(filepath.Join(dir, ".git"), []byte(line+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		c, err := prCheckoutEnv(dir)
		if err != nil || c.WorkTree != dir || c.GitDir != filepath.Clean(gitDir) {
			t.Errorf("%s: %+v, %v", name, c, err)
		}
	}
	for name, line := range map[string]string{"no prefix": "elsewhere", "empty": "gitdir: ", "missing": "gitdir: /nowhere/at/all"} {
		if err := os.WriteFile(filepath.Join(dir, ".git"), []byte(line), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := prCheckoutEnv(dir); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
