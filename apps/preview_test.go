package apps_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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
	t.Run("sessions", func(t *testing.T) {
		testSessions(t, filepath.Join(bin, "tracks-core-v4"))
	})
	t.Run("terminal", func(t *testing.T) {
		testTerminal(t, bin, false)
	})
	t.Run("interactive", func(t *testing.T) {
		testTerminal(t, bin, true)
	})
	t.Run("launcher", func(t *testing.T) {
		testLauncher(t, bin)
	})
}
