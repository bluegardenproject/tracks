package plugin

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/agents"
)

// described is a manifest whose one setting has a description, written
// for the given protocol.
func described(protocol, description string) string {
	return "protocol: " + protocol + "\nname: p\nsettings:\n  - name: x\n    type: string\n    description: " + strconv.Quote(description) +
		"\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n"
}

// named is a manifest written for the given protocol whose display name
// is displayName.
func named(protocol, displayName string) string {
	return "protocol: " + protocol + "\nname: p\ndisplay_name: " + strconv.Quote(displayName) +
		"\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n"
}

func TestParse(t *testing.T) {
	tests := []struct {
		name, yaml string
		says       string // "" for a manifest that parses
	}{
		{"minimal", "protocol: 1\nname: p\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n", ""},
		{"minor as a number", "protocol: 1.0\nname: p\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n", ""},
		{"minor as text", "protocol: \"1.0\"\nname: p\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n", ""},
		{"empty", "", "the file is empty"},
		{"not yaml", "protocol: [1\n", "isn't valid YAML"},
		{"unknown field", "protocol: 1\nname: p\nversion: 2\n", "line 3: unknown field version"},
		{"typo in a component", "protocol: 1\nname: p\ncomponents:\n  - {kind: train, name: t, permission: read}\n", "unknown field permission"},
		{"wrong type", "protocol: 1\nname: p\nengines: claude\n", "should be a list"},
		{"bad protocol", "protocol: one\nname: p\n", `protocol "one" isn't a version`},
		{"newer major", "protocol: 2\nname: p\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n", "speaks protocol 1 only"},
		{"description", described("1.2", "Env tags, comma-separated."), ""},
		{"description at protocol 1.3", described("1.3", "Env tags."), ""},
		{"description below 1.2", described("1.1", "Env tags."), "settings[0].description: needs protocol 1.2; this manifest says protocol 1.1"},
		{"description at bare 1", described("1", "Env tags."), "needs protocol 1.2; this manifest says protocol 1.0"},
		{"description with a line break", described("1.2", "one\ntwo"), "settings[0].description: should be one line of plain text"},
		{"description with a tab", described("1.2", "one\ttwo"), "should be one line of plain text"},
		{"description too long", described("1.2", strings.Repeat("x", 201)), "settings[0].description: is 201 characters; keep it to 200 or fewer"},
		{"description at the limit", described("1.2", strings.Repeat("é", 200)), ""},
		{"description blank", described("1.2", "   "), "settings[0].description: is blank"},
		{"display name", named("1.3", "Acme Logs"), ""},
		{"display name with spaces and capitals", named("1.3", "Datadog for Ledger"), ""},
		{"display name at the limit", named("1.3", strings.Repeat("é", 32)), ""},
		{"display name too long", named("1.3", strings.Repeat("x", 33)), "display_name: is 33 characters; keep it to 32 or fewer"},
		{"display name blank", named("1.3", "  "), "display_name: is blank"},
		{"display name with a line break", named("1.3", "a\nb"), "display_name: should be one line of plain text"},
		{"display name below 1.3", named("1.2", "Datadog"), "display_name: needs protocol 1.3; this manifest says protocol 1.2"},
		{"display name at bare 1", named("1", "Datadog"), "display_name: needs protocol 1.3; this manifest says protocol 1.0"},
		{"display name not text", "protocol: 1.3\nname: p\ndisplay_name: [a]\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n", "should be text"},
		{"newer minor with an unknown field", "protocol: 1.9\nname: p\nsettings:\n  - {name: x, type: string, flair: 1}\n", "needs a newer Tracks: it is written for protocol 1.9 and this Tracks speaks 1.4"},
		{"newer minor still names the field", "protocol: 1.9\nname: p\nsettings:\n  - {name: x, type: string, flair: 1}\n", "line 4: unknown field flair"},
		{"requires_mcp as names and mappings", "protocol: 1.4\nname: p\ncomponents:\n  - kind: train\n    name: t\n    lifecycle: one-shot\n    permissions: read\n    brief: b.md\n    requires_mcp:\n      - Datadog\n      - server: Mixpanel\n        tools: [Run-Query, Get-Events]\n", ""},
		{"requires_mcp mapping typo", "protocol: 1.4\nname: p\ncomponents:\n  - kind: train\n    name: t\n    lifecycle: one-shot\n    permissions: read\n    brief: b.md\n    requires_mcp:\n      - {server: Mixpanel, tool: [Run-Query]}\n", "unknown field tool"},
		{"requires_mcp tools not a list", "protocol: 1.4\nname: p\ncomponents:\n  - kind: train\n    name: t\n    lifecycle: one-shot\n    permissions: read\n    brief: b.md\n    requires_mcp:\n      - {server: Mixpanel, tools: Run-Query}\n", "should be a list"},
		{"requires_mcp a list inside", "protocol: 1.4\nname: p\ncomponents:\n  - kind: train\n    name: t\n    lifecycle: one-shot\n    permissions: read\n    brief: b.md\n    requires_mcp:\n      - [Mixpanel]\n", "its name, or a mapping of server and tools"},
		{"requires_mcp tools null", "protocol: 1.4\nname: p\ncomponents:\n  - kind: train\n    name: t\n    lifecycle: one-shot\n    permissions: read\n    brief: b.md\n    requires_mcp:\n      - {server: Mixpanel, tools: null}\n", "tools: is empty"},
		{"requires_mcp tools left empty", "protocol: 1.4\nname: p\ncomponents:\n  - kind: train\n    name: t\n    lifecycle: one-shot\n    permissions: read\n    brief: b.md\n    requires_mcp:\n      - server: Mixpanel\n        tools:\n", "tools: is empty"},
		{"requires_mcp tools empty list", "protocol: 1.4\nname: p\ncomponents:\n  - kind: train\n    name: t\n    lifecycle: one-shot\n    permissions: read\n    brief: b.md\n    requires_mcp:\n      - {server: Mixpanel, tools: []}\n", "tools: is empty"},
		{"requires_mcp server mapping below 1.4", "protocol: 1.2\nname: p\ncomponents:\n  - kind: train\n    name: t\n    lifecycle: one-shot\n    permissions: read\n    brief: b.md\n    requires_mcp:\n      - {server: Mixpanel}\n", "needs protocol 1.4"},
		{"requires_mcp server mapping at 1.4", "protocol: 1.4\nname: p\ncomponents:\n  - kind: train\n    name: t\n    lifecycle: one-shot\n    permissions: read\n    brief: b.md\n    requires_mcp:\n      - {server: Mixpanel}\n", ""},
		{"requires_mcp connector listed twice", "protocol: 1.4\nname: p\ncomponents:\n  - kind: train\n    name: t\n    lifecycle: one-shot\n    permissions: read\n    brief: b.md\n    requires_mcp:\n      - Mixpanel\n      - claude.ai Mixpanel\n", "listed twice"},
		{"several problems", "protocol: 1\nname: P\ncomponents: []\n", "has 2 problems"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := Parse([]byte(tt.yaml))
			if tt.says == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var ps Problems
			if !errors.As(err, &ps) {
				t.Fatalf("err %v isn't Problems", err)
			}
			if !strings.Contains(err.Error(), tt.says) {
				t.Errorf("%q doesn't say %q", err, tt.says)
			}
		})
	}
}

func TestLabel(t *testing.T) {
	for _, tt := range []struct{ display, want string }{
		{"Acme Logs", "Acme Logs"},
		{"  Datadog for Ledger ", "Datadog for Ledger"},
		{"", "p"},
		{"   ", "p"},
	} {
		if got := (Manifest{Name: "p", DisplayName: tt.display}).Label(); got != tt.want {
			t.Errorf("Label with %q = %q, want %q", tt.display, got, tt.want)
		}
	}
}

func TestNewerTracksOnlyForNewerMinor(t *testing.T) {
	for _, proto := range []string{"1", "1.4"} {
		_, _, err := Parse([]byte("protocol: " + proto + "\nname: p\nsettings:\n  - {name: x, type: string, flair: 1}\n"))
		if err == nil || strings.Contains(err.Error(), "newer Tracks") || !strings.Contains(err.Error(), "unknown field flair") {
			t.Errorf("protocol %s: %v", proto, err)
		}
	}
}

func TestLoadFixture(t *testing.T) {
	m, warnings, err := Load("testdata/acme")
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) > 0 || m.Name != "acme-planning" || len(m.Components) != 2 {
		t.Fatalf("warnings %q, manifest %+v", warnings, m)
	}
	if m.Settings[1].Default != true || m.Components[1].Relay == nil || !m.Components[1].Relay.Reads {
		t.Errorf("manifest %+v", m)
	}
}

func TestLoadDescribedFixtures(t *testing.T) {
	m, warnings, err := Load("testdata/described")
	if err != nil || len(warnings) > 0 {
		t.Fatalf("warnings %q, err %v", warnings, err)
	}
	if m.Protocol.String() != "1.2" || !strings.HasPrefix(m.Settings[0].Description, "Your Datadog env tags") || m.Settings[1].Description != "Stop at the first failing check." {
		t.Errorf("manifest %+v", m)
	}
	_, _, err = Load("testdata/described-old")
	if err == nil || !strings.Contains(err.Error(), "settings[0].description: needs protocol 1.2") {
		t.Errorf("err %v", err)
	}
}

func TestLoadFiles(t *testing.T) {
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.md"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		setup func(dir string) error
		says  string
	}{
		{"missing brief", func(dir string) error { return os.Remove(filepath.Join(dir, "b.md")) }, "b.md isn't in the plugin's folder"},
		{"brief links out", func(dir string) error {
			if err := os.Remove(filepath.Join(dir, "b.md")); err != nil {
				return err
			}
			return os.Symlink(filepath.Join(outside, "secret.md"), filepath.Join(dir, "b.md"))
		}, "leads out of the plugin's folder"},
		{"brief is a folder", func(dir string) error {
			if err := os.Remove(filepath.Join(dir, "b.md")); err != nil {
				return err
			}
			return os.Mkdir(filepath.Join(dir, "b.md"), 0o700)
		}, "should be a file"},
		{"no manifest", func(dir string) error { return os.Remove(filepath.Join(dir, File)) }, "no plugin.yaml"},
		{"manifest is a link", func(dir string) error {
			data, err := os.ReadFile(filepath.Join(dir, File))
			if err != nil {
				return err
			}
			target := filepath.Join(outside, "plugin.yaml")
			if err := os.WriteFile(target, data, 0o600); err != nil {
				return err
			}
			if err := os.Remove(filepath.Join(dir, File)); err != nil {
				return err
			}
			return os.Symlink(target, filepath.Join(dir, File))
		}, "isn't a plain file"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			manifest := "protocol: 1\nname: p\ncomponents:\n  - {kind: track, name: t, base: ask, brief: b.md}\n"
			for name, body := range map[string]string{File: manifest, "b.md": "brief"} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if err := tt.setup(dir); err != nil {
				t.Fatal(err)
			}
			_, _, err := Load(dir)
			if err == nil || !strings.Contains(err.Error(), tt.says) {
				t.Errorf("err %v, want %q", err, tt.says)
			}
		})
	}
}

func TestEnginesAreTheRunners(t *testing.T) {
	var ids []string
	for _, e := range agents.Runners() {
		ids = append(ids, e.ID)
	}
	if !slices.Equal(Engines, ids) {
		t.Errorf("plugin engines %v, runners %v", Engines, ids)
	}
}
