package plugin

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitLocation(t *testing.T) {
	for _, spec := range []string{
		"https://example.org/team/plugin.git#refs/tags/v1.0.0",
		"/local source#feature/review",
		"https://example.org/repo",
	} {
		repo, ref, err := gitLocation(spec)
		want, branch, found := strings.Cut(spec, "#")
		if !found {
			branch = "HEAD"
		}
		if err != nil || repo != want || ref != branch {
			t.Errorf("parse %q: %q %q %v", spec, repo, ref, err)
		}
	}
	for _, spec := range []string{
		"", "relative", "http://example.org/repo", "https://user:pass@example.org/repo",
		"https://example.org/repo?key=value", "ssh://example.org/repo", "file:///repo",
		"/repo#--tags", "/repo#one:two", "/repo#one..two", "/repo#", "/repo\nnext", "/repo\u202enext",
	} {
		if _, _, err := gitLocation(spec); err == nil {
			t.Errorf("accepted %q", spec)
		}
	}
}

func TestGitManifestBoundary(t *testing.T) {
	repo := t.TempDir()
	path := filepath.Join(repo, "plugin.yaml")
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "core.hooksPath=/dev/null", "-c", "user.name=Test", "-c", "user.email=test@example.org"}, args...)...)
		cmd.Dir = repo
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + repo, "GIT_CONFIG_NOSYSTEM=1"}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	run("init", "-q")
	if err := os.Symlink("another-file", path); err != nil {
		t.Fatal(err)
	}
	run("add", "plugin.yaml")
	run("commit", "-qm", "link")
	if _, err := Fetch(repo); err == nil || !strings.Contains(err.Error(), "regular plugin.yaml") {
		t.Fatalf("link: %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, maxBytes+1), 0600); err != nil {
		t.Fatal(err)
	}
	run("add", "plugin.yaml")
	run("commit", "-qm", "oversized")
	if _, err := Fetch(repo); err == nil || !strings.Contains(err.Error(), "128 KiB") {
		t.Fatalf("large file: %v", err)
	}
}

func TestNewer(t *testing.T) {
	for _, tc := range []struct {
		next, old string
		want      bool
	}{
		{"1.10.0", "1.9.8", true}, {"2.0.0", "1.30.0", true}, {"1.0.0", "1.0.0", false},
		{"1.0.1", "1.0.2", false}, {"0.0.100000000000000000000", "0.0.9", true},
	} {
		if Newer(tc.next, tc.old) != tc.want {
			t.Errorf("next %s, old %s", tc.next, tc.old)
		}
	}
}
