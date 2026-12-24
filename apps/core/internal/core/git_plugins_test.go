package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/apps/core/internal/store"
	"github.com/bluegardenproject/tracks/packages/protocol"
)

func TestGitPluginUpdate(t *testing.T) {
	home := t.TempDir()
	repo := filepath.Join(home, "source repo")
	if err := os.Mkdir(repo, 0700); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=Test", "-c", "user.email=test@example.org", "-c", "core.hooksPath=/dev/null"}, args...)...)
		cmd.Dir = repo
		cmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "GIT_CONFIG_NOSYSTEM=1"}
		data, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, data)
		}
		return strings.TrimSpace(string(data))
	}
	run("init", "-q")
	manifest, err := os.ReadFile("../../../../docs/v4/examples/github/plugin.yaml")
	if err != nil {
		t.Fatal(err)
	}
	release := func(version string) string {
		t.Helper()
		text := strings.Replace(string(manifest), "1.0.0", version, 1)
		if err := os.WriteFile(filepath.Join(repo, "plugin.yaml"), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		run("add", "plugin.yaml")
		run("commit", "-qm", version)
		return run("rev-parse", "HEAD")
	}
	first := release("1.0.0")
	run("tag", "-a", "v1", "-m", "first")
	open := func() *service {
		db, err := store.Open(filepath.Join(home, "core.db"))
		if err != nil {
			t.Fatal(err)
		}
		return &service{db: db}
	}
	c := open()
	defer func() { c.db.Close() }()
	call := func(req protocol.Request, want string) protocol.Reply {
		t.Helper()
		req.Version = protocol.Version
		r, err := c.call(req)
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Fatalf("%s: got %v, want %q", req.Op, err, want)
		}
		return r
	}
	inspect := protocol.Request{Op: "inspect_git_plugin", Git: repo}
	initial := call(inspect, "").Plugin
	if initial.Commit != first || initial.Version != "1.0.0" {
		t.Fatalf("initial inspection: %+v", initial)
	}
	run("commit", "--allow-empty", "-qm", "same bytes, different commit")
	install := protocol.Request{Op: "install_git_plugin", Git: repo, Digest: initial.Digest}
	call(install, "inspect")
	inspect.Git = repo + "#v1"
	tagged := call(inspect, "").Plugin
	if tagged.Commit != first || tagged.Digest == initial.Digest {
		t.Fatalf("tag: %+v", tagged)
	}
	install.Git, install.Digest = tagged.Git, tagged.Digest
	call(install, "")
	check := protocol.Request{Op: "inspect_git_plugin", Name: "github", Git: repo, PreviousDigest: tagged.Digest}
	t.Run("reject before invoking Git", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		call(protocol.Request{Op: "install_git_plugin", Git: repo}, "supply its digest")
		wrong := check
		wrong.Git = repo + "-different"
		call(wrong, "same Git repository")
		wrong.PreviousDigest = "stale"
		call(wrong, "installed plugin changed")
	})
	call(check, "no newer version")
	second := release("1.10.0")
	if err := os.WriteFile(filepath.Join(repo, "plugin.yaml"), []byte("uncommitted"), 0600); err != nil {
		t.Fatal(err)
	}
	next := call(check, "").Plugin
	if next.Commit != second || next.Version != "1.10.0" {
		t.Fatalf("update inspection: %+v", next)
	}
	apply := check
	apply.Op, apply.Digest = "update_git_plugin", next.Digest
	station := call(protocol.Request{Op: "create_station", Name: "Team"}, "").StationID
	change := protocol.Request{Op: "enable_plugin", Name: "github", Digest: tagged.Digest, StationID: station}
	call(change, "")
	call(apply, "disable")
	catalogue := protocol.Request{Op: "plugin_catalogue", StationID: station}
	if got := call(catalogue, "").Plugins; len(got) != 1 || got[0].PluginRef != tagged.PluginRef {
		t.Fatal("failed update changed the active snapshot")
	}
	change.Op = "disable_plugin"
	call(change, "")
	depDir, err := filepath.Abs("../../../../docs/v4/examples/tracks-engineering")
	if err != nil {
		t.Fatal(err)
	}
	dep := call(protocol.Request{Op: "inspect_plugin", Dir: depDir}, "").Plugin
	call(protocol.Request{Op: "install_plugin", Dir: depDir, Digest: dep.Digest}, "")
	call(apply, "requires github@1.0.0")
	call(protocol.Request{Op: "remove_plugin", Name: dep.Name, Digest: dep.Digest}, "")
	call(apply, "")
	call(apply, "installed plugin changed")
	if got := call(catalogue, "").Plugins; len(got) != 0 {
		t.Fatal("update enabled a plugin")
	}
	if err := os.Rename(repo, repo+" offline"); err != nil {
		t.Fatal(err)
	}
	if err := c.db.Close(); err != nil {
		t.Fatal(err)
	}
	c = open()
	if refs := call(protocol.Request{Op: "list"}, "").Settings.Plugins; len(refs) != 1 || refs[0] != next.PluginRef {
		t.Fatalf("lost provenance: %+v", refs)
	}
	change.Op, change.Digest = "enable_plugin", next.Digest
	call(change, "")
	if got := call(catalogue, "").Plugins; len(got) != 1 || got[0].PluginRef != next.PluginRef {
		t.Fatal("lost installed snapshot")
	}
}
