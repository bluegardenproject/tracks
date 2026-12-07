package main

import (
	"bytes"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const module = "github.com/bluegardenproject/tracks"

func TestDependenciesStayWithTheChecker(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}} {{.Standard}}", ".").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	allowed := map[string]bool{
		module + "/cmd/tracks-plugin-check": true,
		module + "/internal/plugincheck":    true,
		module + "/internal/plugin":         true,
		"gopkg.in/yaml.v3":                  true,
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		path, std, _ := strings.Cut(line, " ")
		switch {
		case std == "true":
			if path == "net" || strings.HasPrefix(path, "net/") || path == "os/exec" || path == "database/sql" {
				t.Errorf("depends on %s", path)
			}
		case !allowed[path]:
			t.Errorf("depends on %s: the program may use only the check code (%s/internal/plugincheck and plugin) and yaml", path, module)
		}
	}
}

func TestProgram(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "tracks-plugin-check")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	run := func(args ...string) (string, string, int) {
		cmd := exec.Command(bin, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		var exitErr *exec.ExitError
		switch {
		case err == nil:
			return stdout.String(), stderr.String(), 0
		case errors.As(err, &exitErr):
			return stdout.String(), stderr.String(), exitErr.ExitCode()
		}
		t.Fatalf("run %v: %v", args, err)
		return "", "", -1
	}
	good := filepath.Join("..", "..", "internal", "plugin", "testdata", "acme")
	bad := filepath.Join("..", "..", "internal", "plugin", "testdata", "bad")

	out, errOut, code := run(good)
	if want := "ok " + good + " (acme-planning, protocol 1.0)\n"; code != 0 || out != want || errOut != "" {
		t.Errorf("good: code = %d, stdout = %q, stderr = %q", code, out, errOut)
	}
	out, _, code = run(bad)
	if want := filepath.Join(bad, "plugin.yaml") + ": protocol: "; code != 1 || !strings.Contains(out, want) {
		t.Errorf("bad: code = %d, stdout = %q", code, out)
	}
	out, _, code = run("--json", good)
	if code != 0 || !strings.Contains(out, `"ok": true`) {
		t.Errorf("--json: code = %d, stdout = %q", code, out)
	}
	if _, errOut, code = run(); code != 2 || !strings.HasPrefix(errOut, "error: give at least one plugin folder: tracks-plugin-check <folder>...") {
		t.Errorf("no args: code = %d, stderr = %q", code, errOut)
	}
}
