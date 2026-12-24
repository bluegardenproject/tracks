package workflow

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/apps/core/internal/plugin"
	"github.com/bluegardenproject/tracks/packages/protocol"
)

const secret = "S3cr3t-Value"

func example(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "docs", "v4", "examples", name, "plugin.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// resolved runs the real checker over manifests keyed by plugin name.
func resolved(t *testing.T, manifests map[string]string) []protocol.Plugin {
	t.Helper()
	sources := map[string]plugin.Source{}
	for name, text := range manifests {
		sources[name] = plugin.Source{Data: []byte(text)}
	}
	snapshots, err := plugin.Snapshots(sources, "")
	if err != nil {
		t.Fatal(err)
	}
	var plugins []protocol.Plugin
	for _, s := range snapshots {
		plugins = append(plugins, s.Plugin)
	}
	return plugins
}

func examples(t *testing.T) []protocol.Plugin {
	t.Helper()
	return resolved(t, map[string]string{
		"github":             example(t, "github"),
		"tracks-engineering": example(t, "tracks-engineering"),
	})
}

// pairAction exposes the example's internal verify-pair workflow as an action.
func pairAction(t *testing.T) []protocol.Plugin {
	t.Helper()
	text := example(t, "tracks-engineering")
	exposed := strings.Replace(text, "kind: workflow\n    title: Verify", "kind: workflow\n    exposure: action\n    title: Verify", 1)
	if exposed == text {
		t.Fatal("example changed: expected to find verify-pair")
	}
	return resolved(t, map[string]string{"github": example(t, "github"), "tracks-engineering": exposed})
}

type call struct {
	id     string
	target string
	inputs map[string]string
}

// fake answers every step with outputs derived from its ID, unless reply says otherwise.
type fake struct {
	calls []call
	reply func(Step, map[string]string) (map[string]string, error)
}

func (f *fake) invoke(_ context.Context, s Step, in map[string]string) (map[string]string, error) {
	f.calls = append(f.calls, call{s.ID, s.Target.ID, in})
	if f.reply != nil {
		if out, err := f.reply(s, in); out != nil || err != nil {
			return out, err
		}
	}
	return defaults(s), nil
}

func defaults(s Step) map[string]string {
	out := map[string]string{}
	for name, o := range s.Target.Outputs {
		switch o.Type {
		case "boolean":
			out[name] = "true"
		case "url":
			out[name] = "https://example.test/" + s.ID
		default:
			out[name] = s.ID + ":" + name
		}
	}
	return out
}

func (f *fake) ids() []string {
	var ids []string
	for _, c := range f.calls {
		ids = append(ids, c.id)
	}
	return ids
}

func stepIDs(p Plan) []string {
	var ids []string
	for _, s := range p.Steps {
		ids = append(ids, s.ID)
	}
	return ids
}

func compile(t *testing.T, plugins []protocol.Plugin, id string, inputs map[string]string) Plan {
	t.Helper()
	p, err := Compile(plugins, id, inputs)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func wantError(t *testing.T, err error, parts ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected an error containing %q", parts)
	}
	for _, part := range parts {
		if !strings.Contains(err.Error(), part) {
			t.Fatalf("error %q lacks %q", err, part)
		}
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("error leaks a value: %v", err)
	}
}

func equal(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// chain is a plugin whose workflows w0…w<depth> each call the next one fan times;
// the last calls the leaf step.
func chain(t *testing.T, depth, fan int) []protocol.Plugin {
	t.Helper()
	var b strings.Builder
	b.WriteString(`schema: tracks/plugin@2
name: chain
version: 1.0.0
contributions:
  - name: unit
    kind: step
    title: Unit
    description: One unit of work
    permissions: []
`)
	for i := 0; i <= depth; i++ {
		next := fmt.Sprintf("chain/w%d", i+1)
		if i == depth {
			next = "chain/unit"
		}
		exposure := ""
		if i == 0 {
			exposure = "    exposure: action\n"
		}
		fmt.Fprintf(&b, "  - name: w%d\n    kind: workflow\n%s    title: Level %d\n    description: Calls the next level\n    steps:\n", i, exposure, i)
		for j := 0; j < fan; j++ {
			fmt.Fprintf(&b, "      - id: s%d\n        uses: %s\n", j, next)
		}
	}
	return resolved(t, map[string]string{"chain": b.String()})
}

func protocolOutput(typ string) protocol.PluginOutput { return protocol.PluginOutput{Type: typ} }

func protocolInput(typ string) protocol.PluginInput { return protocol.PluginInput{Type: typ} }
