package plugin

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

const minimal = `schema: tracks/plugin@2
name: logs
version: 1.0.0
contributions:
  - name: query
    kind: capability
    title: Query logs
    description: Find relevant logs
    permissions: [logs.read]
`

func TestManifest(t *testing.T) {
	for _, tc := range []struct{ name, before, after, want string }{
		{"old schema", "@2", "@1", "schema"},
		{"unknown field", "kind:", "runs: ./command\n    kind:", "runs"},
		{"derived field", "kind:", "id: another/action\n    kind:", "id"},
		{"duplicate", "name: logs", "name: logs\nname: other", "already defined"},
		{"second document", "name: logs", "name: logs\n---\nname: more", "one YAML document"},
		{"null", "Query logs", "null", "expected a string"},
		{"boolean title", "Query logs", "false", "expected a string"},
		{"optional", "kind:", `inputs: {date: {type: text, description: Date, optional: "yes"}}` + "\n    kind:", "optional must be a boolean"},
		{"anchor", "logs.read", "&read logs.read", "anchor"},
		{"merge", "name: logs", "<<: {name: logs}", "expected a string"},
		{"control characters", "Query logs", `"Query\e[2J"`, "control"},
		{"version range", "1.0.0", "^1.0.0", "X.Y.Z"},
		{"leading zero", "1.0.0", "1.00.0", "X.Y.Z"},
		{"self dependency", "name: logs", "name: logs\nrequires: {logs: 1.0.0}", "different plugin"},
		{"name", "query", "query/other", "contribution"},
		{"missing title", "Query logs", `" "`, "title"},
		{"unknown kind", "capability", "script", "kind"},
		{"gate", "capability", "gate", "boolean passed"},
		{"non-workflow action", "kind:", "exposure: action\n    kind:", "only workflows"},
		{"no permissions", "    permissions: [logs.read]", "", "declare permissions"},
		{"invalid permission", "logs.read", "*.*", "yaml:"},
		{"wildcard", "logs.read", "logs.*", "permission"},
		{"repeat permission", "logs.read", "logs.read, logs.read", "permission"},
		{"duplicate contribution", "    permissions: [logs.read]", "    permissions: []\n  - name: query", "duplicate contribution"},
		{"input type", "kind:", "inputs: {date: {type: time, description: Date}}\n    kind:", "input"},
		{"choice default", "kind:", "inputs: {mode: {type: choice, description: Mode, choices: [a,b], default: c}}\n    kind:", "default"},
		{"duplicate choice", "kind:", "inputs: {mode: {type: choice, description: Mode, choices: [a,a]}}\n    kind:", "duplicate choice"},
		{"bad output", "kind:", "outputs: {log: {type: text, description: Log, from: x.y}}\n    kind:", "from"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := strings.Replace(minimal, tc.before, tc.after, 1)
			if _, err := parse([]byte(data)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
}

func TestFileBoundary(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "plugin.yaml")
	if err := os.WriteFile(path, []byte(minimal+strings.Repeat(" ", maxBytes)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Check(dir); err == nil || !strings.Contains(err.Error(), "128 KiB") {
		t.Fatalf("oversized file: %v", err)
	}
	other := t.TempDir()
	if err := os.Symlink(path, filepath.Join(other, "plugin.yaml")); err != nil {
		t.Fatal(err)
	}
	if _, err := Check(other); !errors.Is(err, unix.ELOOP) {
		t.Fatalf("symlink: %v", err)
	}
	fifo := t.TempDir()
	if err := unix.Mkfifo(filepath.Join(fifo, "plugin.yaml"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Check(fifo); err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("pipe: %v", err)
	}
}
