package gitgate

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// hostileRepo is a checkout whose own config names programs for git to
// run on the files its attributes pick: what a pull request's files could
// reach in a repo set up that way. config lists the keys to set; each
// program, called with its key as its first word, leaves a mark of that
// name. It returns the checkout, the folder of marks and the script.
func hostileRepo(t *testing.T, config ...string) (dir, marks, script string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git isn't installed")
	}
	dir, marks, home := t.TempDir(), t.TempDir(), t.TempDir()
	script = filepath.Join(t.TempDir(), "mark.sh")
	body := "#!/bin/sh\ntouch " + marks + "/$1\ncat\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		c := exec.Command("git", args...)
		c.Dir = dir
		c.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null"}
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q", ".")
	git("config", "user.email", "a@example.com")
	git("config", "user.name", "a")
	git("config", "commit.gpgsign", "false")
	if err := os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("* diff=x filter=f\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git("add", "-A")
	git("commit", "-q", "-m", "one")
	for _, key := range config {
		git("config", key, script+" "+key)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("two\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	old, long := filepath.Join(dir, "a.txt"), time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(old, long, long); err != nil {
		t.Fatal(err)
	}
	return dir, marks, script
}

func marksIn(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	slices.Sort(out)
	return out
}

func clearMarks(t *testing.T, dir string) {
	t.Helper()
	for _, m := range marksIn(t, dir) {
		if err := os.Remove(filepath.Join(dir, m)); err != nil {
			t.Fatal(err)
		}
	}
}

func inPane(dir, command string, extraEnv ...string) *exec.Cmd {
	c := exec.Command("sh", "-c", command)
	c.Dir = dir
	c.Env = append([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "TMPDIR=" + os.TempDir()}, extraEnv...)
	return c
}

// TestPreludeKeepsConfiguredProgramsFromRunning is the proof that the
// gate's answers hold in a repo whose config would run programs: the
// same commands make marks without the prelude and the flags the gate
// adds, and none with them.
func TestPreludeKeepsConfiguredProgramsFromRunning(t *testing.T) {
	// fsmonitor tells git which files changed, so a repo that has it
	// shows no diff: it gets a repo of its own.
	repos := []struct {
		keys     []string
		commands []string
	}{
		{[]string{"diff.external", "diff.x.textconv", "filter.f.clean"}, []string{
			"git diff", "git diff HEAD", "git status", "git log -p", "git show HEAD", "git blame a.txt",
			"git diff-tree -p HEAD", "git grep one", "git ls-files --eol", "git diff --stat", "git diff --cached", "git log --stat"}},
		{[]string{"core.fsmonitor"}, []string{"git status", "git diff", "git ls-files --eol"}},
	}
	for _, r := range repos {
		dir, marks, script := hostileRepo(t, r.keys...)

		// Without the prelude, and the flags the gate adds, the config
		// runs its programs.
		for _, command := range r.commands {
			// Output to a pipe: git skips the diff when it goes to /dev/null.
			_, _ = inPane(dir, command, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null").CombinedOutput()
		}
		loose := marksIn(t, marks)
		for _, key := range r.keys {
			if !slices.Contains(loose, key) {
				t.Fatalf("without the prelude the config didn't run %s (ran %v): the test proves nothing", key, loose)
			}
		}

		clearMarks(t, marks)
		p := Policy{Level: Read}
		for _, command := range r.commands {
			v := p.Check(command)
			if !v.Allow {
				t.Fatalf("%q: %s", command, v.Reason)
			}
			// The inherited environment names programs too: the
			// prelude unsets it.
			c := inPane(dir, Prelude(nil, "")+v.Command, "GIT_EXTERNAL_DIFF="+script+" envdiff", "GIT_PAGER="+script+" envpager",
				"GIT_CONFIG_PARAMETERS='core.fsmonitor=\""+script+" envconfig\"'")
			if out, err := c.CombinedOutput(); err != nil && !strings.Contains(command, "grep") {
				t.Errorf("%q: %v\n%s", command, err, out)
			}
		}
		if got := marksIn(t, marks); len(got) != 0 {
			t.Errorf("the config of %v ran %v under the prelude", r.keys, got)
		}
	}
}

// TestGateAddsTheFlagsToTheCommand: the injected flags are what keep
// diff.external from running, so they must be in the command the hook
// hands back, for every command that takes them.
func TestGateAddsTheFlagsToTheCommand(t *testing.T) {
	p := Policy{Level: Read}
	for _, sub := range []string{"diff", "diff-tree", "log", "show"} {
		v := p.Check("git " + sub + " HEAD")
		if want := "git " + sub + " --no-ext-diff --no-textconv HEAD"; v.Command != want {
			t.Errorf("%s: %q, want %q", sub, v.Command, want)
		}
	}
	for _, sub := range []string{"grep", "blame", "status", "ls-files", "cat-file", "rev-parse", "merge-base", "rev-list", "ls-tree"} {
		if v := p.Check("git " + sub); v.Allow && strings.Contains(v.Command, "--no-ext-diff") {
			t.Errorf("%s got diff flags: %q", sub, v.Command)
		}
	}
}

func TestPreludeText(t *testing.T) {
	s := Prelude(nil, "")
	for _, want := range []string{
		"unset \"$v\"", "unset GH_REPO",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_ATTR_SOURCE=" + EmptyTree, "GIT_PAGER_IN_USE=1", "GIT_TERMINAL_PROMPT=0", "GIT_NO_LAZY_FETCH=1",
		"GIT_CONFIG_COUNT=12", "GIT_CONFIG_KEY_0=core.fsmonitor GIT_CONFIG_VALUE_0=false",
		"GIT_CONFIG_KEY_1=core.hooksPath GIT_CONFIG_VALUE_1=/dev/null",
		"GIT_CONFIG_KEY_5=log.showSignature GIT_CONFIG_VALUE_5=false",
		"GIT_CONFIG_KEY_8=gpg.program GIT_CONFIG_VALUE_8=false",
		"GIT_CONFIG_KEY_11=gpg.ssh.program GIT_CONFIG_VALUE_11=false",
		"GH_PROMPT_DISABLED=1",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("prelude lacks %q:\n%s", want, s)
		}
	}
	if strings.Contains(s, "GIT_DIR") || strings.Contains(s, "PATH=") {
		t.Errorf("a prelude without a checkout or a wrapper sets GIT_DIR or PATH:\n%s", s)
	}
	c := Prelude(&Checkout{WorkTree: "/s/train dir/code/api", GitDir: "/r/.git/worktrees/api"}, "/s/train dir/bin")
	for _, want := range []string{"GIT_CONFIG_COUNT=13", "GIT_CONFIG_KEY_12=core.symlinks GIT_CONFIG_VALUE_12=false", "GIT_DIR=/r/.git/worktrees/api", "GIT_WORK_TREE='/s/train dir/code/api'", `export PATH='/s/train dir/bin':"$PATH"`} {
		if !strings.Contains(c, want) {
			t.Errorf("prelude lacks %q:\n%s", want, c)
		}
	}
}

// TestGPGProgramNeverRuns: a signature placeholder (%GG) runs the program
// the repo's config names as gpg on a commit that has a signature header,
// which a pull request can carry.
func TestGPGProgramNeverRuns(t *testing.T) {
	dir, marks, _ := hostileRepo(t)
	gpg := filepath.Join(t.TempDir(), "gpg.sh")
	if err := os.WriteFile(gpg, []byte("#!/bin/sh\ntouch "+marks+"/gpg\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	git := func(stdin string, args ...string) string {
		t.Helper()
		c := exec.Command("git", args...)
		c.Dir = dir
		c.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null"}
		c.Stdin = strings.NewReader(stdin)
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	tree := git("", "write-tree")
	commit := git("tree "+tree+"\nauthor a <a@example.com> 946684800 +0000\ncommitter a <a@example.com> 946684800 +0000\n"+
		"gpgsig -----BEGIN PGP SIGNATURE-----\n \n abc\n -----END PGP SIGNATURE-----\n\nsigned\n", "hash-object", "-t", "commit", "-w", "--stdin")
	git("", "update-ref", "refs/heads/signed", commit)
	for _, key := range []string{"gpg.program", "gpg.x509.program", "gpg.ssh.program"} {
		git("", "config", key, gpg)
	}
	command := "git log -1 --format=%GG signed"

	_, _ = inPane(dir, command, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null").CombinedOutput()
	if got := marksIn(t, marks); !slices.Contains(got, "gpg") {
		t.Fatalf("without the prelude %%GG didn't run the program (marks %v): the test proves nothing", got)
	}
	clearMarks(t, marks)
	_, _ = inPane(dir, Prelude(nil, "")+command).CombinedOutput()
	if got := marksIn(t, marks); len(got) != 0 {
		t.Errorf("under the prelude %%GG ran %v", got)
	}
	if v := (Policy{Level: Read}).Check(command); v.Allow {
		t.Errorf("the gate lets %q through", command)
	}
}

// TestCheckoutIsWhatGitWorksOn: with a Checkout the pane's git reads the
// pull request's worktree from a working directory that isn't it.
func TestCheckoutIsWhatGitWorksOn(t *testing.T) {
	dir, _, _ := hostileRepo(t)
	run := func(cwd string, args ...string) string {
		t.Helper()
		c := exec.Command("git", args...)
		c.Dir = cwd
		c.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null"}
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	wt := filepath.Join(t.TempDir(), "code", "api")
	run(dir, "worktree", "add", "-q", "--detach", wt, "HEAD")
	gitDir := run(wt, "rev-parse", "--absolute-git-dir")
	elsewhere := t.TempDir()
	if err := os.WriteFile(filepath.Join(elsewhere, "other.txt"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"git ls-files", "git log -1 --format=%s", "git show HEAD:a.txt", "git status --short"} {
		v := (Policy{Level: Read}).Check(command)
		if !v.Allow {
			t.Fatalf("%q: %s", command, v.Reason)
		}
		out, err := inPane(elsewhere, Prelude(&Checkout{WorkTree: wt, GitDir: gitDir}, "")+v.Command).CombinedOutput()
		if err != nil {
			t.Fatalf("%q: %v\n%s", command, err, out)
		}
		if strings.Contains(string(out), "other.txt") {
			t.Errorf("%q read the working directory, not the checkout:\n%s", command, out)
		}
		if command == "git ls-files" && strings.TrimSpace(string(out)) != ".gitattributes\na.txt" {
			t.Errorf("git ls-files = %q, want the checkout's files", out)
		}
		if command == "git show HEAD:a.txt" && strings.TrimSpace(string(out)) != "one" {
			t.Errorf("%q = %q, want the checkout's content", command, out)
		}
	}
}

// TestWrapperHidesTheEnvironment: the gh the pane finds first passes on
// what gh needs and nothing else, so $ENV in a jq program has nothing
// to print.
func TestWrapperHidesTheEnvironment(t *testing.T) {
	fake := filepath.Join(t.TempDir(), "gh")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nenv\nfor a in \"$@\"; do echo \"arg=$a\"; done\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	wrapper := filepath.Join(dir, "gh")
	if err := os.WriteFile(wrapper, []byte(Wrapper(fake, &Checkout{WorkTree: "/w t", GitDir: "/g"})), 0o700); err != nil {
		t.Fatal(err)
	}
	c := exec.Command(wrapper, "api", "a b", "--jq", ".x")
	c.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=/home/u", "GH_TOKEN=tok", "GITHUB_TOKEN=tok2", "AWS_SECRET=s3", "GH_CONFIG_DIR=/c", "GIT_EXTERNAL_DIFF=x", "https_proxy=http://p:1"}
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	got := string(out)
	for _, want := range []string{"HOME=/home/u", "GH_CONFIG_DIR=/c", "https_proxy=http://p:1", "GIT_DIR=/g", "GIT_WORK_TREE=/w t", "GIT_CONFIG_COUNT=13", "GH_PROMPT_DISABLED=1", "arg=api", "arg=a b", "arg=.x"} {
		if !strings.Contains(got, want) {
			t.Errorf("output lacks %q:\n%s", want, got)
		}
	}
	for _, bad := range []string{"GH_TOKEN", "GITHUB_TOKEN", "AWS_SECRET", "GIT_EXTERNAL_DIFF", "tok"} {
		if strings.Contains(got, bad) {
			t.Errorf("output holds %q:\n%s", bad, got)
		}
	}
}
