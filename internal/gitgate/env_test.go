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
			c := inPane(dir, Prelude()+v.Command, "GIT_EXTERNAL_DIFF="+script+" envdiff", "GIT_PAGER="+script+" envpager",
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
	s := Prelude()
	for _, want := range []string{
		"unset \"$v\"", "unset GH_REPO",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_ATTR_SOURCE=" + EmptyTree, "GIT_PAGER_IN_USE=1", "GIT_TERMINAL_PROMPT=0",
		"GIT_CONFIG_COUNT=8", "GIT_CONFIG_KEY_0=core.fsmonitor GIT_CONFIG_VALUE_0=false",
		"GIT_CONFIG_KEY_1=core.hooksPath GIT_CONFIG_VALUE_1=/dev/null",
		"GIT_CONFIG_KEY_5=log.showSignature GIT_CONFIG_VALUE_5=false",
		"GH_PROMPT_DISABLED=1",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("prelude lacks %q:\n%s", want, s)
		}
	}
}
