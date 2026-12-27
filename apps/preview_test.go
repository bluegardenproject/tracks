package apps_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

func TestPreviewBinaries(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "preview bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(bin, "tracks"), "stable")
	build := exec.Command("sh", "install.sh", bin)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("install previews: %v\n%s", err, out)
	}
	if read(t, filepath.Join(bin, "tracks")) != "stable" {
		t.Fatal("preview installer changed v3")
	}
	home := t.TempDir()
	for _, name := range []string{"tracks-core-v4", "tracks-v4"} {
		t.Run(name, func(t *testing.T) {
			run := func(arg string) string {
				t.Helper()
				cmd := exec.Command(filepath.Join(bin, name), arg)
				cmd.Dir = home
				cmd.Env = []string{
					"HOME=" + home,
					"XDG_CONFIG_HOME=" + home + "/config",
					"XDG_STATE_HOME=" + home + "/state",
				}
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("%s %s: %v\n%s", name, arg, err, out)
				}
				return string(out)
			}
			version := run("--version")
			if !strings.HasPrefix(version, name+" version 4.") || !strings.Contains(version, fmt.Sprintf("API %d", protocol.Version)) {
				t.Errorf("unexpected version: %q", version)
			}
			paths := run("paths")
			run("--help")
			if name == "tracks-v4" {
				run("stop-core")
			}
			for _, path := range []string{"/config/tracks-v4", "/state/tracks-v4", "/state/tracks-v4/core.sock"} {
				if !strings.Contains(paths, home+path+"\n") {
					t.Errorf("missing %s in %q", path, paths)
				}
			}
			if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
				t.Fatalf("expected untouched home, got %v, %v", entries, err)
			}
		})
	}
	t.Run("plugin-check", func(t *testing.T) {
		testPluginCheck(t, filepath.Join(bin, "tracks-core-v4"))
	})
	t.Run("sessions", func(t *testing.T) {
		testSessions(t, filepath.Join(bin, "tracks-core-v4"))
	})
	t.Run("terminal", func(t *testing.T) {
		testTerminal(t, bin, nil)
	})
	t.Run("interactive", func(t *testing.T) {
		testTerminal(t, bin, exerciseTrack)
	})
	t.Run("orchestration", func(t *testing.T) {
		testTerminal(t, bin, exerciseTeam)
	})
	t.Run("launcher", func(t *testing.T) {
		testLauncher(t, bin)
	})
}

func testPluginCheck(t *testing.T, core string) {
	home := t.TempDir()
	examples, err := filepath.Abs("../docs/v4/examples")
	if err != nil {
		t.Fatal(err)
	}
	check := func(names ...string) *exec.Cmd {
		args := []string{"plugin", "check"}
		for _, name := range names {
			args = append(args, filepath.Join(examples, name))
		}
		cmd := exec.Command(core, args...)
		cmd.Dir = home
		cmd.Env = []string{"HOME=" + home, "PATH=" + home, "XDG_CONFIG_HOME=" + home + "/config", "XDG_STATE_HOME=" + home + "/state"}
		return cmd
	}
	var diagnostic bytes.Buffer
	missing := check("tracks-engineering")
	missing.Stderr = &diagnostic
	if out, err := missing.Output(); err == nil || len(out) != 0 || !strings.Contains(diagnostic.String(), "missing plugin github@1.0.0") {
		t.Fatalf("missing dependency: %s, %v, %s", out, err, diagnostic.String())
	}
	out, err := check("tracks-engineering", "github").CombinedOutput()
	if err != nil {
		t.Fatalf("plugin check: %s, %v", out, err)
	}
	other, err := check("github", "tracks-engineering").CombinedOutput()
	if err != nil || !bytes.Equal(out, other) {
		t.Fatalf("different catalogue for reversed directories: %s, %v", other, err)
	}
	var packages []struct {
		Contributions []struct {
			ID, Exposure string
			Permissions  []string
			Steps        []struct {
				ID, Uses string
				Needs    []string
			}
		}
	}
	if err := json.Unmarshal(out, &packages); err != nil {
		t.Fatal(err)
	}
	var actions []string
	var pair bool
	for _, p := range packages {
		for _, c := range p.Contributions {
			if c.Exposure == "action" {
				actions = append(actions, c.ID)
			}
			if c.ID == "tracks-engineering/verify-pair" {
				pair = c.Exposure == "internal" && slices.Equal(c.Permissions, []string{"agent.invoke", "github.pull-requests.read"}) &&
					len(c.Steps) == 4 && c.Steps[0].Uses == "github/review" && c.Steps[1].Uses == "github/review" &&
					slices.Equal(c.Steps[2].Needs, []string{"core-review"}) && slices.Equal(c.Steps[3].Needs, []string{"terminal-review"})
			}
		}
	}
	if !pair || !slices.Equal(actions, []string{"github/review"}) {
		t.Fatalf("unexpected catalogue: %s", out)
	}
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatalf("plugin check changed the profile: %v, %v", entries, err)
	}
}
