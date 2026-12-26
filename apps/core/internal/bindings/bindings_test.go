package bindings

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/apps/core/internal/plugin"
	"github.com/bluegardenproject/tracks/packages/protocol"
)

func examples(t *testing.T) []protocol.Plugin {
	t.Helper()
	sources := map[string]plugin.Source{}
	for _, name := range []string{"github", "review-board"} {
		data, err := os.ReadFile(filepath.Join("../../../../docs/v4/examples", name, "plugin.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		sources[name] = plugin.Source{Data: data}
	}
	items, err := plugin.Snapshots(sources, "")
	if err != nil {
		t.Fatal(err)
	}
	return []protocol.Plugin{items[0].Plugin, items[1].Plugin}
}

func TestInspectionRejectsUnsupportedWiring(t *testing.T) {
	for name, change := range map[string]func(github, board []protocol.Contribution){
		"caller text as findings": func(_, b []protocol.Contribution) {
			b[1].Inputs["untrusted"] = protocol.PluginInput{Type: "text"}
			b[1].Steps[2].With["report"] = "inputs.untrusted"
		},
		"caller text as diff": func(g, b []protocol.Contribution) {
			g[2].Inputs["untrusted"] = protocol.PluginInput{Type: "text"}
			g[2].Steps[1].With["change"] = "inputs.untrusted"
			b[1].Inputs["untrusted"] = protocol.PluginInput{Type: "text"}
			b[1].Steps[0].With["untrusted"] = "inputs.untrusted"
			b[1].Steps[1].With["untrusted"] = "inputs.untrusted"
		},
		"diff as review evidence": func(g, _ []protocol.Contribution) {
			g[2].Outputs["findings"] = protocol.PluginOutput{Type: "text", From: "fetch.change"}
		},
		"unapproved gate": func(_, b []protocol.Contribution) {
			b[0].Permissions = []string{"some.other"}
		},
		"post-decision work": func(_, b []protocol.Contribution) {
			b[1].Steps[1].Needs = []string{"accept-left"}
		},
		"untrusted capability": func(g, _ []protocol.Contribution) {
			g[0].Permissions = append(g[0].Permissions, "extra.write")
		},
		"repeated output": func(_, b []protocol.Contribution) {
			b[1].Outputs["duplicate"] = b[1].Outputs["first-accepted"]
		},
	} {
		t.Run(name, func(t *testing.T) {
			cat := examples(t)
			change(cat[0].Contributions, cat[1].Contributions)
			a := Inspect(cat, cat[1])[0]
			if a.Problem == "" || a.Access != "" {
				t.Fatalf("offered unsafe approval: %+v", a)
			}
		})
	}
}

func TestRawChangeCannotBeExported(t *testing.T) {
	cat := examples(t)
	cat[0].Contributions[2].Outputs["raw"] = protocol.PluginOutput{Type: "text", From: "fetch.change"}
	if a := Inspect(cat, cat[0])[0]; !strings.Contains(a.Problem, "raw provider") {
		t.Fatalf("incorrect inspection: %+v", a)
	}
}

func TestReviewBudget(t *testing.T) {
	cat := examples(t)
	w := &cat[1].Contributions[2]
	w.Outputs = nil
	w.Steps[1].When = "inputs.twice"
	if a := Inspect(cat, cat[1])[1]; !strings.Contains(a.Problem, "unconditional") {
		t.Fatalf("could skip every review: %+v", a)
	}
	w.Steps[1].When = ""
	for i := 3; i <= 8; i++ {
		review := w.Steps[1]
		review.ID = fmt.Sprintf("review-%d", i)
		w.Steps = append(w.Steps, review)
	}
	if a := Inspect(cat, cat[1])[1]; a.Problem != "" || !strings.Contains(a.Access, "up to 8") {
		t.Fatalf("approval omitted a possible review: %+v", a)
	}
	extra := w.Steps[1]
	extra.ID = "ninth"
	w.Steps = append(w.Steps, extra)
	if a := Inspect(cat, cat[1])[1]; a.Problem == "" {
		t.Fatalf("no review budget enforced: %+v", a)
	}
}

func TestNestedControls(t *testing.T) {
	cat := examples(t)
	parent := protocol.Contribution{
		ID: "review-board/outer", Kind: "workflow", Exposure: "action",
		Inputs: map[string]protocol.PluginInput{"link": {Type: "url"}, "extra": {Type: "boolean"}},
		Steps: []protocol.PluginStep{
			{ID: "inner", Uses: "review-board/second-opinion", With: map[string]string{"pr": "inputs.link", "twice": "inputs.extra"}},
		},
	}
	cat[1].Contributions = append(cat[1].Contributions, parent)
	actions := Inspect(cat, cat[1])
	a := actions[len(actions)-1]
	preview := strings.Join(a.Preview, "\n")
	for _, want := range []string{"inputs.link", "up to 1 retry", "if extra", "inner/primary"} {
		if !strings.Contains(preview, want) {
			t.Fatalf("missing %q in preview: %+v", want, a)
		}
	}
	in := map[string]string{"link": "https://github.com/example/repo/pull/1", "extra": "true"}
	p, err := Compile(cat, parent.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	if op := p.Operations["inner/extra"]; op.Skip(in) || !op.Skip(map[string]string{"extra": "false"}) {
		t.Fatal("lost forwarded condition")
	}
	cat[1].Contributions[3].Steps = append(parent.Steps, protocol.PluginStep{
		ID: "after", Uses: "review-board/accept", With: map[string]string{"report": "inner.report"},
	})
	if _, err := Compile(cat, parent.ID, in); err == nil || !strings.Contains(err.Error(), "conditional") {
		t.Fatalf("accepted downstream of a nested skip: %v", err)
	}
}
