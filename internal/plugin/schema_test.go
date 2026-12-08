package plugin

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/golden"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"gopkg.in/yaml.v3"
)

func TestSchemaGolden(t *testing.T) {
	got, err := Schema()
	if err != nil {
		t.Fatal(err)
	}
	golden.Check(t, filepath.Join("..", "..", "docs", "plugin.schema.json"), string(got))
}

func TestSchemaValidation(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "plugin.schema.json"))
	if err != nil {
		t.Fatalf("read schema: %v", err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("parse schema JSON: %v", err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource(SchemaID, doc); err != nil {
		t.Fatalf("add schema resource: %v", err)
	}
	sch, err := c.Compile(SchemaID)
	if err != nil {
		t.Fatalf("compile schema: %v", err)
	}

	validateYAML := func(t *testing.T, data []byte) error {
		t.Helper()
		var v any
		if err := yaml.Unmarshal(data, &v); err != nil {
			t.Fatalf("unmarshal yaml: %v", err)
		}
		return sch.Validate(v)
	}

	t.Run("testdata/acme", func(t *testing.T) {
		data, err := os.ReadFile(filepath.Join("testdata", "acme", File))
		if err != nil {
			t.Fatal(err)
		}
		if err := validateYAML(t, data); err != nil {
			t.Errorf("valid fixture failed schema: %v", err)
		}
	})

	t.Run("testdata/bad", func(t *testing.T) {
		data, err := os.ReadFile(filepath.Join("testdata", "bad", File))
		if err != nil {
			t.Fatal(err)
		}
		if err := validateYAML(t, data); err == nil {
			t.Errorf("bad fixture unexpectedly passed schema")
		}
	})

	validCases := []struct {
		name, yaml string
	}{
		{"minimal track", "protocol: 1\nname: p\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n"},
		{"minor number", "protocol: 1.1\nname: p\ncomponents:\n  - {kind: track, name: t, base: work, brief: b.md}\n"},
		{"minor string", "protocol: \"1.2\"\nname: p\ncomponents:\n  - {kind: track, name: t, base: plan, brief: b.md}\n"},
		{"train with defaults", "protocol: 1.1\nname: p\nengines: [claude]\ncomponents:\n  - {kind: train, name: helper, lifecycle: one-shot, permissions: read, brief: b.md, defaults: {engine: claude, model: sonnet}}\n"},
		{"int setting", "protocol: 1\nname: p\nsettings:\n  - {name: max_runs, type: int, default: 3}\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n"},
		{"string setting with values", "protocol: 1\nname: p\nsettings:\n  - {name: mode, type: string, values: [fast, slow], default: fast}\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n"},
		{"display name", "protocol: 1.3\nname: p\ndisplay_name: Datadog for Ledger\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n"},
		{"requires connector names", "protocol: 1.1\nname: p\ncomponents:\n  - {kind: train, name: t, lifecycle: one-shot, permissions: read, brief: b.md, requires_mcp: [Mixpanel, \"Mixpanel EU MCP (For Agent Intent & Platform)\"]}\n"},
		{"requires server and tools", "protocol: 1.4\nname: p\ncomponents:\n  - kind: train\n    name: t\n    lifecycle: one-shot\n    permissions: read\n    brief: b.md\n    requires_mcp: [Datadog, {server: Mixpanel, tools: [Run-Query, Get-Events]}]\n"},
		{"setting with a description", "protocol: 1.2\nname: p\nsettings:\n  - {name: x, type: string, description: \"Env tags, comma-separated.\"}\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n"},
	}
	for _, tc := range validCases {
		t.Run("valid/"+tc.name, func(t *testing.T) {
			if err := validateYAML(t, []byte(tc.yaml)); err != nil {
				t.Errorf("expected valid, got: %v", err)
			}
		})
	}

	invalidCases := []struct {
		name, yaml string
	}{
		{"unknown top-level field", "protocol: 1\nname: p\nversion: 2\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n"},
		{"unknown component field", "protocol: 1\nname: p\ncomponents:\n  - {kind: train, name: t, lifecycle: one-shot, permissions: read, brief: b.md, extra: true}\n"},
		{"wrong protocol major", "protocol: 2\nname: p\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n"},
		{"bad protocol string", "protocol: \"2.0\"\nname: p\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n"},
		{"bad plugin name", "protocol: 1\nname: Bad Name\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n"},
		{"unknown engine", "protocol: 1\nname: p\nengines: [vim]\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n"},
		{"duplicate engine", "protocol: 1\nname: p\nengines: [claude, claude]\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n"},
		{"empty components", "protocol: 1\nname: p\ncomponents: []\n"},
		{"reserved component name", "protocol: 1\nname: p\ncomponents:\n  - {kind: train, name: reviewer, lifecycle: one-shot, permissions: read, brief: b.md}\n"},
		{"train field on track", "protocol: 1\nname: p\ncomponents:\n  - {kind: track, name: t, base: plan, brief: b.md, permissions: read}\n"},
		{"track field on train", "protocol: 1\nname: p\ncomponents:\n  - {kind: train, name: t, lifecycle: one-shot, permissions: read, brief: b.md, base: plan}\n"},
		{"bad base", "protocol: 1\nname: p\ncomponents:\n  - {kind: track, name: t, base: review, brief: b.md}\n"},
		{"bad lifecycle", "protocol: 1\nname: p\ncomponents:\n  - {kind: train, name: t, lifecycle: forever, permissions: read, brief: b.md}\n"},
		{"bad permissions", "protocol: 1\nname: p\ncomponents:\n  - {kind: train, name: t, lifecycle: one-shot, permissions: root, brief: b.md}\n"},
		{"relay sends notice", "protocol: 1\nname: p\ncomponents:\n  - {kind: train, name: t, lifecycle: one-shot, permissions: read, brief: b.md, relay: {sends: [notice]}}\n"},
		{"bad setting type", "protocol: 1\nname: p\nsettings:\n  - {name: x, type: float}\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n"},
		{"values on bool setting", "protocol: 1\nname: p\nsettings:\n  - {name: x, type: bool, values: [a]}\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n"},
		{"bool default type mismatch", "protocol: 1\nname: p\nsettings:\n  - {name: x, type: bool, default: 3}\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n"},
		{"int default type mismatch", "protocol: 1\nname: p\nsettings:\n  - {name: x, type: int, default: \"3\"}\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n"},
		{"empty action", "protocol: 1\nname: p\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md, actions: [\"   \"]}\n"},
		{"absolute brief", "protocol: 1\nname: p\ncomponents:\n  - {kind: track, name: t, base: ask, brief: /etc/passwd}\n"},
		{"parent brief", "protocol: 1\nname: p\ncomponents:\n  - {kind: track, name: t, base: ask, brief: ../x.md}\n"},
		{"display name too long", "protocol: 1.3\nname: p\ndisplay_name: \"" + strings.Repeat("x", 33) + "\"\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n"},
		{"display name with a line break", "protocol: 1.3\nname: p\ndisplay_name: \"a\\nb\"\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n"},
		{"display name not text", "protocol: 1.3\nname: p\ndisplay_name: 3\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n"},
		{"description too long", "protocol: 1.2\nname: p\nsettings:\n  - {name: x, type: string, description: \"" + strings.Repeat("x", 201) + "\"}\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n"},
		{"description with a line break", "protocol: 1.2\nname: p\nsettings:\n  - {name: x, type: string, description: \"a\\nb\"}\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n"},
		{"requires name with a quote", "protocol: 1.1\nname: p\ncomponents:\n  - {kind: train, name: t, lifecycle: one-shot, permissions: read, brief: b.md, requires_mcp: [\"my 'server'\"]}\n"},
		{"requires name with a trailing space", "protocol: 1.1\nname: p\ncomponents:\n  - {kind: train, name: t, lifecycle: one-shot, permissions: read, brief: b.md, requires_mcp: [\"a \"]}\n"},
		{"requires name too long", "protocol: 1.1\nname: p\ncomponents:\n  - {kind: train, name: t, lifecycle: one-shot, permissions: read, brief: b.md, requires_mcp: [" + strings.Repeat("a", 101) + "]}\n"},
		{"requires tools without a server", "protocol: 1.4\nname: p\ncomponents:\n  - kind: train\n    name: t\n    lifecycle: one-shot\n    permissions: read\n    brief: b.md\n    requires_mcp: [{tools: [a]}]\n"},
		{"requires tools empty", "protocol: 1.4\nname: p\ncomponents:\n  - kind: train\n    name: t\n    lifecycle: one-shot\n    permissions: read\n    brief: b.md\n    requires_mcp: [{server: Mixpanel, tools: []}]\n"},
		{"requires tools twice", "protocol: 1.4\nname: p\ncomponents:\n  - kind: train\n    name: t\n    lifecycle: one-shot\n    permissions: read\n    brief: b.md\n    requires_mcp: [{server: Mixpanel, tools: [a, a]}]\n"},
		{"requires tool glob", "protocol: 1.4\nname: p\ncomponents:\n  - kind: train\n    name: t\n    lifecycle: one-shot\n    permissions: read\n    brief: b.md\n    requires_mcp: [{server: Mixpanel, tools: [\"Get-*\"]}]\n"},
		{"requires mapping typo", "protocol: 1.4\nname: p\ncomponents:\n  - kind: train\n    name: t\n    lifecycle: one-shot\n    permissions: read\n    brief: b.md\n    requires_mcp: [{server: Mixpanel, tool: [a]}]\n"},
		{"description not text", "protocol: 1.2\nname: p\nsettings:\n  - {name: x, type: string, description: 3}\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n"},
	}
	for _, tc := range invalidCases {
		t.Run("invalid/"+tc.name, func(t *testing.T) {
			if err := validateYAML(t, []byte(tc.yaml)); err == nil {
				t.Errorf("expected invalid, but schema accepted:\n%s", tc.yaml)
			}
		})
	}
}
