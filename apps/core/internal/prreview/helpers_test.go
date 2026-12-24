package prreview

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	head1   = "1111111111111111111111111111111111111111"
	head2   = "2222222222222222222222222222222222222222"
	prURL   = "https://github.com/octo/repo/pull/7"
	diffOne = "diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -1 +1 @@\n-old\n+new\n"
	diffTwo = diffOne + "diff --git a/b.go b/b.go\n--- a/b.go\n+++ b/b.go\n@@ -1 +1 @@\n-x\n+y\n"
)

// sandbox isolates one test: a temporary HOME and XDG tree, a PATH holding
// only deterministic fake executables, and poisoned credentials that must
// never reach a child.
type sandbox struct {
	t    *testing.T
	home string
}

func newSandbox(t *testing.T) *sandbox {
	t.Helper()
	home := t.TempDir()
	bin := filepath.Join(home, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	t.Setenv("GH_TOKEN", "poison-gh-token")
	t.Setenv("GITHUB_TOKEN", "poison-github-token")
	t.Setenv("GH_HOST", "poison.example")
	t.Setenv("TRACKS_ID", "poison-track")
	t.Setenv("TRACKS_RELAY_TOKEN", "poison-relay")
	t.Setenv("ANTHROPIC_API_KEY", "")
	os.Unsetenv("ANTHROPIC_API_KEY")
	return &sandbox{t: t, home: home}
}

// only makes the fakes the sole executables a child can find, so no real
// gh, op or claude on the machine can run.
func (s *sandbox) only() {
	s.t.Helper()
	s.t.Setenv("PATH", filepath.Join(s.home, "bin"))
}

func (s *sandbox) write(name, content string) {
	s.t.Helper()
	if err := os.WriteFile(filepath.Join(s.home, name), []byte(content), 0o644); err != nil {
		s.t.Fatal(err)
	}
}

func (s *sandbox) read(name string) string {
	s.t.Helper()
	b, err := os.ReadFile(filepath.Join(s.home, name))
	if err != nil {
		return ""
	}
	return string(b)
}

func (s *sandbox) exists(name string) bool {
	_, err := os.Stat(filepath.Join(s.home, name))
	return err == nil
}

func (s *sandbox) install(name, script string) {
	s.t.Helper()
	path := filepath.Join(s.home, "bin", name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		s.t.Fatal(err)
	}
}

func viewJSON(head string, files int) string {
	return `{"headRefOid":"` + head + `","changedFiles":` + strconv.Itoa(files) + `,"url":"` + prURL + `"}`
}

// installGH installs a fake gh that serves fixtures from HOME and records
// every argument vector and its environment. view1.json, view2.json, ...
// override view.json for the nth `pr view`. fail.<sub> makes that subcommand
// exit 1 after printing the file to stderr; hang.<sub> makes it sleep.
func (s *sandbox) installGH() {
	s.install("gh", `
echo "$*" >> "$HOME/gh.args"
pwd > "$HOME/gh.cwd"
env | sort > "$HOME/gh.env"
sub="$2"
if [ "$sub" = view ]; then
  n=$(cat "$HOME/n" 2>/dev/null || echo 0); n=$((n+1)); echo $n > "$HOME/n"
fi
if [ -f "$HOME/fail.$sub" ]; then cat "$HOME/fail.$sub" >&2; echo "stdout leak" ; exit 1; fi
if [ -f "$HOME/hang.$sub" ]; then echo $$ > "$HOME/pid"; sleep 30 & echo $! > "$HOME/pid2"; wait; fi
case "$sub" in
  view) f="$HOME/view$n.json"; [ -f "$f" ] || f="$HOME/view.json"; cat "$f";;
  diff) cat "$HOME/diff.txt";;
esac
`)
}

func (s *sandbox) gh(view string, diff string) {
	s.t.Helper()
	s.installGH()
	s.write("view.json", view)
	s.write("diff.txt", diff)
}

func (s *sandbox) ghLines() []string {
	return strings.Split(strings.TrimSpace(s.read("gh.args")), "\n")
}

// gone waits for the process whose pid the fake recorded to disappear.
func (s *sandbox) gone(pidFile string) bool {
	s.t.Helper()
	var pid int
	for range 250 {
		if b := strings.TrimSpace(s.read(pidFile)); b != "" {
			pid, _ = strconv.Atoi(b)
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if pid == 0 {
		s.t.Fatal("the fake never started its child")
	}
	for range 100 {
		if syscall.Kill(pid, 0) != nil {
			return true
		}
		time.Sleep(30 * time.Millisecond)
	}
	return false
}

// started waits until the fake has recorded its grandchild.
func (s *sandbox) started() {
	s.t.Helper()
	for range 500 {
		if strings.TrimSpace(s.read("pid2")) != "" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	s.t.Error("the fake never started its grandchild")
}

func hasEnv(env, name string) bool {
	for _, line := range strings.Split(env, "\n") {
		if strings.HasPrefix(line, name+"=") {
			return true
		}
	}
	return false
}
