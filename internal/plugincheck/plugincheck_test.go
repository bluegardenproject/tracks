package plugincheck

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var (
	good = filepath.Join("..", "plugin", "testdata", "acme")
	bad  = filepath.Join("..", "plugin", "testdata", "bad")
)

func run(args ...string) (stdout, stderr string, code int) {
	var out, errOut bytes.Buffer
	code = Main("check", args, &out, &errOut)
	return out.String(), errOut.String(), code
}

func TestMainGoodFolder(t *testing.T) {
	out, errOut, code := run(good)
	if code != ExitOK || errOut != "" {
		t.Fatalf("code = %d, stderr = %q", code, errOut)
	}
	if want := "ok " + good + " (acme-planning, protocol 1.0)\n"; out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
}

func TestMainBadFolder(t *testing.T) {
	out, _, code := run(bad)
	if code != ExitProblems {
		t.Fatalf("code = %d, want %d", code, ExitProblems)
	}
	prefix := filepath.Join(bad, "plugin.yaml") + ": "
	for _, want := range []string{prefix + "protocol: ", prefix + "name: ", prefix + "components[0].name: "} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout missing %q:\n%s", want, out)
		}
	}
}

func TestMainChecksEveryFolder(t *testing.T) {
	out, _, code := run(good, bad)
	if code != ExitProblems {
		t.Fatalf("code = %d, want %d", code, ExitProblems)
	}
	if !strings.Contains(out, "ok "+good+" ") || !strings.Contains(out, filepath.Join(bad, "plugin.yaml")+": protocol:") {
		t.Errorf("stdout:\n%s", out)
	}
}

func TestMainMissingFolder(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope")
	out, _, code := run(missing)
	if code != ExitProblems || !strings.Contains(out, filepath.Join(missing, "plugin.yaml")+": no plugin folder") {
		t.Errorf("code = %d, stdout = %q", code, out)
	}
}

func TestMainWarningsKeepExitZero(t *testing.T) {
	dir := t.TempDir()
	manifest := "protocol: 1.99\nname: future\ncomponents:\n  - {kind: track, name: t, base: plan, brief: b.md}\n"
	for name, body := range map[string]string{"plugin.yaml": manifest, "b.md": "brief"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, _, code := run(dir)
	if code != ExitOK || !strings.Contains(out, "warning: The plugin is written for protocol 1.99") {
		t.Errorf("code = %d, stdout = %q", code, out)
	}
}

func TestMainJSON(t *testing.T) {
	for _, args := range [][]string{{"--json", good, bad}, {good, bad, "--json"}} {
		out, _, code := run(args...)
		if code != ExitProblems {
			t.Fatalf("%v: code = %d", args, code)
		}
		var results []Result
		if err := json.Unmarshal([]byte(out), &results); err != nil {
			t.Fatalf("%v: invalid JSON: %v\n%s", args, err, out)
		}
		if len(results) != 2 || !results[0].OK || results[1].OK || results[0].Name != "acme-planning" {
			t.Errorf("%v: results = %+v", args, results)
		}
		if strings.Contains(out, `null`) {
			t.Errorf("JSON should use [] instead of null:\n%s", out)
		}
	}
}

func TestMainUsage(t *testing.T) {
	for name, args := range map[string][]string{
		"no folders":   {},
		"only a flag":  {"--json"},
		"unknown flag": {"--bogus", good},
	} {
		out, errOut, code := run(args...)
		if code != ExitUsage || out != "" || !strings.HasPrefix(errOut, "error: ") {
			t.Errorf("%s: code = %d, stdout = %q, stderr = %q", name, code, out, errOut)
		}
	}
	out, _, code := run("--help")
	if code != ExitOK || !strings.Contains(out, "Usage:\n  check [--json] <folder>...") {
		t.Errorf("--help: code = %d, stdout = %q", code, out)
	}
}

func TestMainDoubleDashEndsFlags(t *testing.T) {
	_, errOut, code := run("--", "--json")
	if code != ExitProblems || errOut != "" {
		t.Errorf("code = %d, stderr = %q: --json after -- is a folder", code, errOut)
	}
}

func TestHomeIsExpanded(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	manifest := "protocol: 1.0\nname: home\ncomponents:\n  - {kind: track, name: t, base: plan, brief: b.md}\n"
	for name, body := range map[string]string{"plugin.yaml": manifest, "b.md": "brief"} {
		if err := os.WriteFile(filepath.Join(home, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if results, ok := Folders([]string{"~"}); !ok || results[0].Name != "home" {
		t.Errorf("results = %+v", results)
	}
}
