package workflow

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

func TestReviewPlan(t *testing.T) {
	plan := compile(t, examples(t), "github/review", map[string]string{"pr": "https://github.com/o/r/pull/1"})
	equal(t, stepIDs(plan), []string{"fetch", "inspect"})
	if plan.Steps[0].Target.ID != "github/read-pr" || plan.Steps[1].Target.ID != "github/reviewer" ||
		plan.Steps[0].Target.Kind != "capability" || plan.Steps[1].Target.Kind != "specialist" {
		t.Fatalf("wrong targets: %+v", plan.Steps)
	}
}

func TestRepeatedWorkflowGetsDistinctPathIDs(t *testing.T) {
	plan := compile(t, pairAction(t), "tracks-engineering/verify-pair", map[string]string{
		"core": "https://github.com/o/core/pull/1", "terminal": "https://github.com/o/terminal/pull/2",
	})
	equal(t, stepIDs(plan), []string{
		"core-review/fetch", "core-review/inspect", "terminal-review/fetch", "terminal-review/inspect",
		"check-core", "check-terminal",
	})
	for _, s := range plan.Steps[:2] {
		if s.Target.ID != map[string]string{"core-review/fetch": "github/read-pr", "core-review/inspect": "github/reviewer"}[s.ID] {
			t.Fatalf("wrong target for %s: %s", s.ID, s.Target.ID)
		}
	}
	if gate := plan.Steps[4].Target; gate.Kind != "gate" || gate.ID != "tracks-engineering/quality-check" {
		t.Fatalf("gates belong in the plan: %+v", gate)
	}
}

func TestOnlyActionWorkflows(t *testing.T) {
	plugins := examples(t)
	for _, tc := range []struct{ id, want string }{
		{"tracks-engineering/verify-pair", "not an action workflow"},
		{"github/read-pr", "not an action workflow"},
		{"github/missing", "unknown workflow"},
		{"github", "invalid workflow ID"},
		{"GitHub/review", "invalid workflow ID"},
		{"", "invalid workflow ID"},
	} {
		_, err := Compile(plugins, tc.id, map[string]string{"pr": "https://github.com/o/r/pull/1"})
		wantError(t, err, tc.want)
	}
}

func TestInvalidInputs(t *testing.T) {
	plugins := examples(t)
	good := "https://github.com/o/r/pull/1"
	for _, tc := range []struct {
		name   string
		inputs map[string]string
		want   string
	}{
		{"nil", nil, `input "pr" is required`},
		{"unknown", map[string]string{"pr": good, "extra": "x"}, `unknown input "extra"`},
		{"unknown hides odd names", map[string]string{"pr": good, "Bad_" + secret: "x"}, "unknown input <invalid name>"},
		{"empty", map[string]string{"pr": " "}, `input "pr" is empty`},
		{"scheme", map[string]string{"pr": "ftp://example.test/" + secret}, "expected an http or https URL"},
		{"credentials", map[string]string{"pr": "https://user:" + secret + "@example.test/pr"}, "without credentials"},
		{"space", map[string]string{"pr": "https://example.test/a b" + secret}, "expected an http or https URL"},
		{"no host", map[string]string{"pr": "https://:443/" + secret}, "expected an http or https URL"},
		{"relative", map[string]string{"pr": "/pull/" + secret}, "expected an http or https URL"},
		{"control", map[string]string{"pr": "https://example.test/\x00" + secret}, "control character"},
		{"long", map[string]string{"pr": "https://example.test/" + strings.Repeat("a", maxURLBytes)}, "exceeds"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Compile(plugins, "github/review", tc.inputs)
			wantError(t, err, tc.want)
			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("expected ErrInvalidInput, got %v", err)
			}
		})
	}
}

const options = `schema: tracks/plugin@2
name: options
version: 1.0.0
contributions:
  - name: render
    kind: step
    title: Render
    description: Render a page
    permissions: []
    inputs:
      title: {type: text, description: Page title}
      mode: {type: choice, description: Delivery, choices: [none, draft, ready], default: draft}
      note: {type: text, optional: true, description: Extra note}
      dry-run: {type: boolean, optional: true, description: Skip effects}
    outputs:
      page: {type: text, description: Result}
  - name: inner
    kind: workflow
    title: Inner
    description: Render with the defaults
    inputs:
      title: {type: text, description: Page title}
      mode: {type: choice, description: Delivery, choices: [none, draft, ready], default: draft}
    steps:
      - id: render
        uses: options/render
        with: {title: inputs.title, mode: inputs.mode}
    outputs:
      page: {type: text, description: Result, from: render.page}
  - name: run
    kind: workflow
    exposure: action
    title: Run
    description: Render directly and through the inner workflow
    inputs:
      title: {type: text, description: Page title}
      mode: {type: choice, description: Delivery, choices: [none, draft, ready], default: draft}
      note: {type: text, optional: true, description: Extra note}
      dry-run: {type: boolean, optional: true, description: Skip effects}
    steps:
      - id: direct
        uses: options/render
        with: {title: inputs.title, mode: inputs.mode, note: inputs.note, dry-run: inputs.dry-run}
      - id: nested
        uses: options/inner
        with: {title: inputs.title}
    outputs:
      direct: {type: text, description: Direct result, from: direct.page}
      nested: {type: text, description: Nested result, from: nested.page}
`

func TestDefaultsAndOptionalInputs(t *testing.T) {
	plugins := resolved(t, map[string]string{"options": options})
	var f fake
	out, err := compile(t, plugins, "options/run", map[string]string{"title": "T"}).Run(t.Context(), f.invoke)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, f.ids(), []string{"direct", "nested/render"})
	if got := f.calls[0].inputs; len(got) != 2 || got["title"] != "T" || got["mode"] != "draft" {
		t.Fatalf("absent optional inputs must stay absent: %v", got)
	}
	if got := f.calls[1].inputs; len(got) != 2 || got["mode"] != "draft" {
		t.Fatalf("a nested workflow applies its own default: %v", got)
	}
	if out["direct"] != "direct:page" || out["nested"] != "nested/render:page" || len(out) != 2 {
		t.Fatalf("unexpected outputs %v", out)
	}

	f = fake{}
	_, err = compile(t, plugins, "options/run", map[string]string{
		"title": "T", "mode": "ready", "note": "n", "dry-run": "false",
	}).Run(t.Context(), f.invoke)
	if err != nil {
		t.Fatal(err)
	}
	if got := f.calls[0].inputs; len(got) != 4 || got["mode"] != "ready" || got["note"] != "n" || got["dry-run"] != "false" {
		t.Fatalf("supplied inputs must reach the step: %v", got)
	}
	if f.calls[1].inputs["mode"] != "draft" {
		t.Fatalf("the nested default doesn't follow the outer choice: %v", f.calls[1].inputs)
	}
}

func TestChoiceAndBooleanInputs(t *testing.T) {
	plugins := resolved(t, map[string]string{"options": options})
	for name, inputs := range map[string]map[string]string{
		"choice":  {"title": "T", "mode": secret},
		"boolean": {"title": "T", "dry-run": secret},
		"yes":     {"title": "T", "dry-run": "yes"},
		"case":    {"title": "T", "mode": "Draft"},
		"title":   {"mode": "none"},
		"utf8":    {"title": "\xff" + secret},
		"long":    {"title": strings.Repeat("a", maxInputBytes+1)},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Compile(plugins, "options/run", inputs)
			wantError(t, err, "invalid workflow input")
		})
	}
	multiline := map[string]string{"title": "a\nb\tc", "note": strings.Repeat("é", maxInputBytes/2)}
	compile(t, plugins, "options/run", multiline)
}

const ordering = `schema: tracks/plugin@2
name: ordering
version: 1.0.0
contributions:
  - name: unit
    kind: step
    title: Unit
    description: One unit of work
    permissions: []
    inputs:
      after: {type: text, optional: true, description: Earlier result}
    outputs:
      out: {type: text, description: Result}
  - name: go
    kind: workflow
    exposure: action
    title: Go
    description: Declared out of order
    steps:
      - id: report
        uses: ordering/unit
        with: {after: second.out}
      - id: solo
        uses: ordering/unit
      - id: first
        uses: ordering/unit
      - id: second
        uses: ordering/unit
        needs: [first]
    outputs:
      report: {type: text, description: Final, from: report.out}
`

func TestOrderFollowsPrerequisitesThenDeclaration(t *testing.T) {
	plan := compile(t, resolved(t, map[string]string{"ordering": ordering}), "ordering/go", nil)
	equal(t, stepIDs(plan), []string{"solo", "first", "second", "report"})
	for range 3 {
		again := compile(t, resolved(t, map[string]string{"ordering": ordering}), "ordering/go", nil)
		equal(t, stepIDs(again), stepIDs(plan))
	}
}

func TestMissingDependencyIsUnsatisfied(t *testing.T) {
	_, err := Compile(pairActionWithout(t, "github"), "tracks-engineering/verify-pair", map[string]string{
		"core": "https://example.test/1", "terminal": "https://example.test/2",
	})
	wantError(t, err, `"github/review", which isn't in the catalogue`)
}

func pairActionWithout(t *testing.T, name string) []protocol.Plugin {
	t.Helper()
	var plugins []protocol.Plugin
	for _, p := range pairAction(t) {
		if p.Name != name {
			plugins = append(plugins, p)
		}
	}
	return plugins
}

func TestLimits(t *testing.T) {
	for _, tc := range []struct {
		name       string
		depth, fan int
		ok         bool
	}{
		{"deepest allowed", maxDepth - 1, 1, true},
		{"too deep", maxDepth, 1, false},
		{"exactly the leaf limit", maxDepth - 1, 2, true},
		{"too many leaves", 3, 5, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan, err := Compile(chain(t, tc.depth, tc.fan), "chain/w0", nil)
			if tc.ok {
				if err != nil {
					t.Fatal(err)
				}
				if len(plan.Steps) > maxLeaves {
					t.Fatalf("%d steps", len(plan.Steps))
				}
				return
			}
			if !errors.Is(err, ErrLimit) {
				t.Fatalf("expected ErrLimit, got %v", err)
			}
		})
	}
}

func TestInstanceLimit(t *testing.T) {
	// 200 leaves, but every one sits behind a chain of workflows.
	var b strings.Builder
	b.WriteString("schema: tracks/plugin@2\nname: wide\nversion: 1.0.0\ncontributions:\n")
	b.WriteString("  - {name: unit, kind: step, title: Unit, description: Work, permissions: []}\n")
	for i := 1; i <= 6; i++ {
		next := fmt.Sprintf("wide/b%d", i+1)
		if i == 6 {
			next = "wide/unit"
		}
		fmt.Fprintf(&b, "  - name: b%d\n    kind: workflow\n    title: B\n    description: Chain\n    steps:\n      - {id: next, uses: %s}\n", i, next)
	}
	b.WriteString("  - name: top\n    kind: workflow\n    exposure: action\n    title: Top\n    description: Wide\n    steps:\n")
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&b, "      - {id: s%d, uses: wide/b1}\n", i)
	}
	_, err := Compile(resolved(t, map[string]string{"wide": b.String()}), "wide/top", nil)
	wantError(t, err, "step instances")
	if !errors.Is(err, ErrLimit) {
		t.Fatalf("expected ErrLimit, got %v", err)
	}
}

func TestOversizedWorkflowIsRefused(t *testing.T) {
	steps := make([]protocol.PluginStep, maxInstances+1)
	for i := range steps {
		steps[i] = protocol.PluginStep{ID: fmt.Sprintf("s%d", i), Uses: "p/u"}
	}
	plugins := []protocol.Plugin{{PluginRef: protocol.PluginRef{Name: "p"}, Contributions: []protocol.Contribution{
		{ID: "p/a", Kind: "workflow", Exposure: "action", Steps: steps},
		{ID: "p/u", Kind: "step"},
	}}}
	_, err := Compile(plugins, "p/a", nil)
	if !errors.Is(err, ErrLimit) {
		t.Fatalf("expected ErrLimit, got %v", err)
	}
}

func TestDefendsAgainstUnresolvedCatalogues(t *testing.T) {
	leaf := func(id string) protocol.Contribution {
		return protocol.Contribution{ID: id, Kind: "step", Permissions: []string{}}
	}
	workflow := func(id string, steps ...protocol.PluginStep) protocol.Contribution {
		return protocol.Contribution{ID: id, Kind: "workflow", Exposure: "action", Permissions: []string{}, Steps: steps}
	}
	one := func(cs ...protocol.Contribution) []protocol.Plugin {
		return []protocol.Plugin{{PluginRef: protocol.PluginRef{Name: "p"}, Contributions: cs}}
	}
	use := func(id, uses string, needs ...string) protocol.PluginStep {
		return protocol.PluginStep{ID: id, Uses: uses, Needs: needs}
	}
	withs := func(id, uses, input, from string) protocol.PluginStep {
		return protocol.PluginStep{ID: id, Uses: uses, With: map[string]string{input: from}}
	}
	withInputs := func(c protocol.Contribution, name string, in protocol.PluginInput) protocol.Contribution {
		c.Inputs = map[string]protocol.PluginInput{name: in}
		return c
	}
	withInput := func(c protocol.Contribution, name, typ string) protocol.Contribution {
		return withInputs(c, name, protocol.PluginInput{Type: typ})
	}
	withOutput := func(c protocol.Contribution, name, typ string) protocol.Contribution {
		c.Outputs = map[string]protocol.PluginOutput{name: {Type: typ}}
		return c
	}
	withExport := func(c protocol.Contribution, name, from string) protocol.Contribution {
		c.Outputs = map[string]protocol.PluginOutput{name: {Type: "text", From: from}}
		return c
	}
	for _, tc := range []struct {
		name    string
		plugins []protocol.Plugin
		want    string
	}{
		{"recursion", one(workflow("p/a", use("again", "p/a"))), "recursive workflow call: p/a → p/a"},
		{"indirect recursion", one(workflow("p/a", use("b", "p/b")), func() protocol.Contribution {
			c := workflow("p/b", use("a", "p/a"))
			c.Exposure = ""
			return c
		}()), "recursive workflow call"},
		{"cycle", one(workflow("p/a", use("x", "p/u", "y"), use("y", "p/u", "x")), leaf("p/u")), "cycle among x, y"},
		{"self need", one(workflow("p/a", use("x", "p/u", "x")), leaf("p/u")), "cycle among x"},
		{"unknown need", one(workflow("p/a", use("x", "p/u", "nope")), leaf("p/u")), "unknown step"},
		{"reserved ID", one(workflow("p/a", use("inputs", "p/u")), leaf("p/u")), "reserved"},
		{"duplicate ID", one(workflow("p/a", use("x", "p/u"), use("x", "p/u")), leaf("p/u")), "duplicate step ID"},
		{"no steps", one(workflow("p/a")), "needs steps"},
		{"duplicate contribution", one(leaf("p/u"), leaf("p/u")), "duplicate contribution"},
		{"foreign contribution", one(leaf("q/u")), "doesn't belong"},
		{"unknown kind", one(workflow("p/a", use("x", "p/u")), protocol.Contribution{ID: "p/u", Kind: "daemon"}), "unknown contribution kind"},
		{"bad type", one(workflow("p/a", use("x", "p/u")), protocol.Contribution{ID: "p/u", Kind: "step", Outputs: map[string]protocol.PluginOutput{"o": {Type: "number"}}}), "unsupported type"},
		{"gate without passed", one(workflow("p/a", use("x", "p/u")), protocol.Contribution{ID: "p/u", Kind: "gate"}), "boolean passed"},
		{"unbound required input", one(workflow("p/a", use("x", "p/u")), protocol.Contribution{ID: "p/u", Kind: "step", Inputs: map[string]protocol.PluginInput{"i": {Type: "text"}}}), "missing required input"},
		{"unknown with input", one(workflow("p/a", withs("x", "p/u", "z", "inputs.i")), leaf("p/u")), "unknown input"},
		{"unknown workflow input", one(workflow("p/a", withs("x", "p/u", "t", "inputs.nope")), withInput(leaf("p/u"), "t", "text")), "incompatible workflow input"},
		{"input type", one(withInputs(workflow("p/a", withs("x", "p/u", "t", "inputs.i")), "i", protocol.PluginInput{Type: "text", Optional: true}), withInput(leaf("p/u"), "t", "url")), "incompatible workflow input"},
		{"optional for required", one(withInputs(workflow("p/a", withs("x", "p/u", "t", "inputs.i")), "i", protocol.PluginInput{Type: "text", Optional: true}), withInput(leaf("p/u"), "t", "text")), "incompatible workflow input"},
		{"output type", one(workflow("p/a", use("x", "p/o"), withs("y", "p/u", "t", "x.o")), withOutput(leaf("p/o"), "o", "text"), withInput(leaf("p/u"), "t", "boolean")), "expected a boolean step output"},
		{"unknown source step", one(workflow("p/a", withs("x", "p/u", "t", "ghost.o")), withInput(leaf("p/u"), "t", "text")), "unknown step"},
		{"unknown exported output", one(withExport(workflow("p/a", use("x", "p/u")), "r", "ghost.o"), leaf("p/u")), "expected a text step output"},
		{"choice needs choices", one(workflow("p/a", use("x", "p/u")), withInput(leaf("p/u"), "t", "choice")), "two or more choices"},
		{"default on text", one(workflow("p/a", use("x", "p/u")), withInputs(leaf("p/u"), "t", protocol.PluginInput{Type: "text", Default: "d"})), "only choice inputs"},
		{"undeclared dependency", append(one(workflow("p/a", use("x", "q/u"))), protocol.Plugin{PluginRef: protocol.PluginRef{Name: "q"}, Contributions: []protocol.Contribution{leaf("q/u")}}), "direct dependency"},
		{"wrong version", pinned("1.0.1"), "pinned version"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Compile(tc.plugins, "p/a", nil)
			wantError(t, err, tc.want)
		})
	}
}

// pinned is p/a using q/u, with p requiring q at the given version while q is 1.0.0.
func pinned(version string) []protocol.Plugin {
	return []protocol.Plugin{
		{
			PluginRef: protocol.PluginRef{Name: "p"}, Requires: map[string]string{"q": version},
			Contributions: []protocol.Contribution{{ID: "p/a", Kind: "workflow", Exposure: "action", Steps: []protocol.PluginStep{{ID: "x", Uses: "q/u"}}}},
		},
		{PluginRef: protocol.PluginRef{Name: "q", Version: "1.0.0"}, Contributions: []protocol.Contribution{{ID: "q/u", Kind: "step"}}},
	}
}

func TestPinnedDependencyIsAccepted(t *testing.T) {
	compile(t, pinned("1.0.0"), "p/a", nil)
}
