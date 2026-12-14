package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/plugincheck"
)

func TestApproveNeedsATerminal(t *testing.T) {
	var out bytes.Buffer
	if ok, err := approve(strings.NewReader("y\n"), &out, false, "Install?"); ok || !errors.Is(err, errNoTerminal) {
		t.Errorf("a reader approved: %v, %v", ok, err)
	}
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	if ok, err := approve(null, &out, false, "Install?"); ok || !errors.Is(err, errNoTerminal) {
		t.Errorf("%s approved: %v, %v", os.DevNull, ok, err)
	}
	if ok, err := approve(strings.NewReader(""), &out, true, "Install?"); !ok || err != nil || out.Len() > 0 {
		t.Errorf("--yes: %v, %v, %q", ok, err, out.String())
	}
}

func TestAbsPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	wd, _ := os.Getwd()
	for in, want := range map[string]string{
		"~/p": filepath.Join(home, "p"), "~": home, "./p": filepath.Join(wd, "p"), "/a/../b": "/b",
	} {
		if got, err := absPath(in); err != nil || got != want {
			t.Errorf("absPath(%q) = %q, %v", in, got, err)
		}
	}
}

func runPluginCheck(args ...string) (stdout, stderr string, err error) {
	root := newRoot("test")
	var outBuf, errBuf bytes.Buffer
	root.SetOut(&outBuf)
	root.SetErr(&errBuf)
	root.SetArgs(append([]string{"plugin", "check"}, args...))
	err = root.Execute()
	return outBuf.String(), errBuf.String(), err
}

func assertExitCode(t *testing.T, err error, want int) {
	t.Helper()
	if want == 0 {
		if err != nil {
			t.Fatalf("expected exit 0, got err: %v", err)
		}
		return
	}
	var exitErr *ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("expected ExitError(%d), got %T: %v", want, err, err)
	}
	if exitErr.Code != want {
		t.Fatalf("exit code = %d, want %d (err: %v)", exitErr.Code, want, exitErr.Err)
	}
}

func TestPluginCheckGoodAndBad(t *testing.T) {
	good := filepath.Join("..", "plugin", "testdata", "acme")
	bad := filepath.Join("..", "plugin", "testdata", "bad")

	t.Run("good folder", func(t *testing.T) {
		out, _, err := runPluginCheck(good)
		assertExitCode(t, err, 0)
		want := "ok " + good + " (acme-planning, protocol 1.0)\n"
		if out != want {
			t.Errorf("stdout = %q, want %q", out, want)
		}
	})

	t.Run("bad folder", func(t *testing.T) {
		out, _, err := runPluginCheck(bad)
		assertExitCode(t, err, 1)
		prefix := filepath.Join(bad, "plugin.yaml") + ": "
		for _, want := range []string{
			prefix + "protocol: ",
			prefix + "name: ",
			prefix + "engines[0]: ",
			prefix + "components[0].name: ",
			prefix + "components[0].lifecycle: ",
			prefix + "components[0].permissions: ",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("stdout missing %q:\n%s", want, out)
			}
		}
	})

	t.Run("descriptions at protocol 1.2", func(t *testing.T) {
		dir := filepath.Join("..", "plugin", "testdata", "described")
		out, _, err := runPluginCheck(dir)
		assertExitCode(t, err, 0)
		if want := "ok " + dir + " (described, protocol 1.2)\n"; out != want {
			t.Errorf("stdout = %q, want %q", out, want)
		}
	})

	t.Run("descriptions below protocol 1.2", func(t *testing.T) {
		dir := filepath.Join("..", "plugin", "testdata", "described-old")
		out, _, err := runPluginCheck(dir)
		assertExitCode(t, err, 1)
		if want := filepath.Join(dir, "plugin.yaml") + ": settings[0].description: needs protocol 1.2"; !strings.Contains(out, want) {
			t.Errorf("stdout missing %q:\n%s", want, out)
		}
	})

	t.Run("display name at protocol 1.3", func(t *testing.T) {
		dir := filepath.Join("..", "plugin", "testdata", "named")
		out, _, err := runPluginCheck(dir)
		assertExitCode(t, err, 0)
		if want := "ok " + dir + " (named, protocol 1.3)\n"; out != want {
			t.Errorf("stdout = %q, want %q", out, want)
		}
	})

	t.Run("display name below protocol 1.3", func(t *testing.T) {
		dir := filepath.Join("..", "plugin", "testdata", "named-old")
		out, _, err := runPluginCheck(dir)
		assertExitCode(t, err, 1)
		if want := filepath.Join(dir, "plugin.yaml") + ": display_name: needs protocol 1.3"; !strings.Contains(out, want) {
			t.Errorf("stdout missing %q:\n%s", want, out)
		}
	})

	t.Run("mixed folders checks all", func(t *testing.T) {
		out, _, err := runPluginCheck(good, bad)
		assertExitCode(t, err, 1)
		if !strings.Contains(out, "ok "+good+" (acme-planning, protocol 1.0)\n") {
			t.Errorf("missing good line:\n%s", out)
		}
		if !strings.Contains(out, filepath.Join(bad, "plugin.yaml")+": protocol:") {
			t.Errorf("missing bad line:\n%s", out)
		}
	})

	t.Run("missing folder", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "does-not-exist")
		out, _, err := runPluginCheck(missing)
		assertExitCode(t, err, 1)
		wantPrefix := filepath.Join(missing, "plugin.yaml") + ": no plugin folder"
		if !strings.Contains(out, wantPrefix) {
			t.Errorf("stdout = %q, want prefix %q", out, wantPrefix)
		}
	})

	t.Run("newer minor warns", func(t *testing.T) {
		dir := t.TempDir()
		manifest := "protocol: 1.99\nname: future\ncomponents:\n  - {kind: track, name: t, base: plan, brief: b.md}\n"
		if err := os.WriteFile(filepath.Join(dir, "plugin.yaml"), []byte(manifest), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "b.md"), []byte("brief"), 0o600); err != nil {
			t.Fatal(err)
		}
		out, _, err := runPluginCheck(dir)
		assertExitCode(t, err, 0)
		if !strings.Contains(out, "ok "+dir+" (future, protocol 1.99)\n") {
			t.Errorf("missing ok line:\n%s", out)
		}
		if !strings.Contains(out, "warning: The plugin is written for protocol 1.99") {
			t.Errorf("missing warning line:\n%s", out)
		}
	})
}

func TestPluginCheckJSON(t *testing.T) {
	good := filepath.Join("..", "plugin", "testdata", "acme")
	bad := filepath.Join("..", "plugin", "testdata", "bad")

	out, _, err := runPluginCheck("--json", good, bad)
	assertExitCode(t, err, 1)

	var results []plugincheck.Result
	if err := json.Unmarshal([]byte(out), &results); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out)
	}
	if len(results) != 2 {
		t.Fatalf("len(results) = %d, want 2", len(results))
	}

	r0 := results[0]
	if !r0.OK || r0.Folder != good || r0.Name != "acme-planning" || r0.Protocol != "1.0" {
		t.Errorf("results[0] = %+v", r0)
	}
	if r0.Problems == nil || len(r0.Problems) != 0 || r0.Warnings == nil || len(r0.Warnings) != 0 {
		t.Errorf("expected empty non-nil slices on results[0]: %+v", r0)
	}

	r1 := results[1]
	if r1.OK || r1.Folder != bad || len(r1.Problems) == 0 {
		t.Errorf("results[1] = %+v", r1)
	}
	if r1.Problems[0].Field == "" || r1.Problems[0].Message == "" {
		t.Errorf("expected field and message on problem: %+v", r1.Problems[0])
	}
	if strings.Contains(out, `"problems": null`) || strings.Contains(out, `"warnings": null`) {
		t.Errorf("JSON should use [] instead of null:\n%s", out)
	}
}

func TestPluginCheckUsageErrors(t *testing.T) {
	t.Run("no folders", func(t *testing.T) {
		_, _, err := runPluginCheck()
		assertExitCode(t, err, 2)
	})
	t.Run("unknown flag", func(t *testing.T) {
		_, _, err := runPluginCheck("--bogus", ".")
		assertExitCode(t, err, 2)
	})
}

func TestPluginCheckMatchesTheProgram(t *testing.T) {
	good := filepath.Join("..", "plugin", "testdata", "acme")
	bad := filepath.Join("..", "plugin", "testdata", "bad")
	for _, args := range [][]string{{good}, {bad}, {good, bad}, {"--json", good, bad}, {bad, "--json"}, {}, {"--bogus", good}} {
		out, _, err := runPluginCheck(args...)
		var progOut, progErr bytes.Buffer
		code := plugincheck.Main("tracks plugin check", args, &progOut, &progErr)
		var exitErr *ExitError
		want := 0
		if errors.As(err, &exitErr) {
			want = exitErr.Code
		}
		if code != want || progOut.String() != out {
			t.Errorf("%v: program exits %d with %q, tracks plugin check exits %d with %q", args, code, progOut.String(), want, out)
		}
	}
}

func TestPluginListWritesNothing(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	root := newRoot("test")
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetArgs([]string{"plugin", "list"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "No plugins.") {
		t.Errorf("printed %q, want it to say there are no plugins", out.String())
	}
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Errorf("listing plugins left %v in the home folder, %v", entries, err)
	}
}
