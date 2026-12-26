package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const controlsHead = `schema: tracks/plugin@2
name: ops
version: 1.0.0
contributions:
  - name: read
    kind: capability
    title: Read
    description: Read data
    permissions: [ops.read]
    inputs:
      target: {type: text, description: Target}
    outputs:
      data: {type: text, description: Data}
  - name: check
    kind: gate
    title: Check
    description: Check data
    permissions: []
    outputs:
      passed: {type: boolean, description: Passed}
  - name: sub
    kind: workflow
    title: Sub
    description: Nested workflow
    inputs:
      target: {type: text, description: Target}
    steps:
      - id: inner
        uses: ops/read
        with: {target: inputs.target}
    outputs:
      data: {type: text, description: Data, from: inner.data}
  - name: run
    kind: workflow
    title: Run
    description: Run with controls
    inputs:
      target: {type: text, description: Target}
      deep: {type: boolean, description: Also go deep}
      soft: {type: boolean, optional: true, description: Maybe}
      mode: {type: text, description: Mode}
    steps:
`

const controlsSteps = `      - id: main
        uses: ops/read
        retries: 2
        with: {target: inputs.target}
      - id: extra
        uses: ops/read
        when: inputs.deep
        retries: 1
        with: {target: inputs.target}
    outputs:
      result: {type: text, description: Result, from: main.data}
`

func controls(steps string) string { return controlsHead + steps }

func TestControlsValid(t *testing.T) {
	cat, err := together(t, controls(controlsSteps))
	if err != nil {
		t.Fatal(err)
	}
	steps := cat[0].Contributions[3].Steps
	if steps[0].When != "" || steps[0].Retries != 2 || steps[1].When != "inputs.deep" || steps[1].Retries != 1 {
		t.Fatalf("controls not bound: %+v", steps)
	}
	for _, retries := range []string{"0", "1", "2"} {
		text := strings.Replace(controls(controlsSteps), "retries: 2", "retries: "+retries, 1)
		if _, err := together(t, text); err != nil {
			t.Fatalf("retries %s: %v", retries, err)
		}
	}
}

func TestControlsSnapshot(t *testing.T) {
	snaps, err := Snapshots(map[string]Source{"ops": {Data: []byte(controls(controlsSteps))}}, "")
	if err != nil {
		t.Fatal(err)
	}
	steps := snaps[0].Contributions[3].Steps
	if steps[1].When != "inputs.deep" || steps[1].Retries != 1 || steps[0].Retries != 2 {
		t.Fatalf("snapshot lost controls: %+v", steps)
	}
	data, err := json.Marshal(steps)
	if err != nil || !strings.Contains(string(data), `"when":"inputs.deep"`) || !strings.Contains(string(data), `"retries":1`) {
		t.Fatalf("json: %s %v", data, err)
	}
	var round []struct {
		When    string
		Retries int
	}
	if err := json.Unmarshal(data, &round); err != nil || round[1].When != "inputs.deep" || round[1].Retries != 1 {
		t.Fatalf("round trip: %+v %v", round, err)
	}
}

func TestControlsAbsentStaysCompatible(t *testing.T) {
	plain := strings.NewReplacer("        retries: 2\n", "", "        when: inputs.deep\n", "", "        retries: 1\n", "").Replace(controls(controlsSteps))
	snaps, err := Snapshots(map[string]Source{"ops": {Data: []byte(plain)}}, "")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(snaps[0].Plugin)
	if strings.Contains(string(data), `"when"`) || strings.Contains(string(data), `"retries"`) {
		t.Fatalf("absent controls appear in JSON: %s", data)
	}
	sources := map[string]Source{}
	for _, name := range []string{"github", "tracks-engineering"} {
		path := filepath.Join("../../../../docs/v4/examples", name, "plugin.yaml")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		sources[name] = Source{Data: data}
	}
	all, err := Snapshots(sources, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range all {
		data, _ := json.Marshal(s.Plugin)
		if strings.Contains(string(data), `"when"`) || strings.Contains(string(data), `"retries"`) {
			t.Fatalf("example %s gained controls", s.Name)
		}
	}
}

func TestControlsRejected(t *testing.T) {
	for _, tc := range []struct{ name, before, after, want string }{
		{"unknown input", "when: inputs.deep", "when: inputs.nope", "unknown workflow input"},
		{"optional input", "when: inputs.deep", "when: inputs.soft", "required boolean"},
		{"non boolean input", "when: inputs.deep", "when: inputs.mode", "required boolean"},
		{"step output", "when: inputs.deep", "when: main.data", "when must be"},
		{"expression", "when: inputs.deep", "when: inputs.deep == true", "when must be"},
		{"negation", "when: inputs.deep", "when: '!inputs.deep'", "when must be"},
		{"nested key", "when: inputs.deep", "when: inputs.deep.value", "when must be"},
		{"empty", "when: inputs.deep", "when: ''", "when must be"},
		{"boolean literal", "when: inputs.deep", "when: true", "expected a string"},
		{"null", "when: inputs.deep", "when:", "expected a string"},
		{"list", "when: inputs.deep", "when: [inputs.deep]", "cannot unmarshal"},
		{"gate", "id: extra\n        uses: ops/read\n        when: inputs.deep\n        retries: 1\n        with: {target: inputs.target}",
			"id: extra\n        uses: ops/check\n        when: inputs.deep", "conditional"},
		{"workflow", "id: extra\n        uses: ops/read\n        when: inputs.deep\n        retries: 1",
			"id: extra\n        uses: ops/sub\n        when: inputs.deep", "cannot be conditional"},
		{"explicit needs", "      - id: extra", "      - id: after\n        uses: ops/check\n        needs: [extra]\n      - id: extra", "needs this conditional"},
		{"data use", "with: {target: inputs.target}\n    outputs:\n      result", "with: {target: inputs.target}\n      - id: after\n        uses: ops/read\n        with: {target: extra.data}\n    outputs:\n      result", "needs this conditional"},
		{"workflow output", "from: main.data", "from: extra.data", "exports this conditional"},
		{"retries 3", "retries: 2", "retries: 3", "retries must be 0, 1 or 2"},
		{"retries negative", "retries: 2", "retries: -1", "retries must be"},
		{"retries plus", "retries: 2", "retries: +2", "retries must be"},
		{"retries leading zero", "retries: 2", "retries: 02", "retries must be"},
		{"retries hex", "retries: 2", "retries: 0x2", "retries must be"},
		{"retries octal", "retries: 2", "retries: 0o2", "retries must be"},
		{"retries underscore", "retries: 2", "retries: 1_0", "retries must be"},
		{"retries float", "retries: 2", "retries: 1.0", "expected a string"},
		{"retries quoted", "retries: 2", `retries: "2"`, "cannot unmarshal"},
		{"retries string", "retries: 2", "retries: two", "cannot unmarshal"},
		{"retries boolean", "retries: 2", "retries: true", "expected a string"},
		{"retries null", "retries: 2", "retries:", "expected a string"},
		{"retries list", "retries: 2", "retries: [2]", "expected a string"},
		{"retries tagged", "retries: 2", "retries: !!int 2", "explicit tag"},
		{"retries on workflow", "id: extra\n        uses: ops/read\n        when: inputs.deep\n        retries: 1",
			"id: extra\n        uses: ops/sub\n        retries: 1", "only allowed on capability"},
		{"retries 0 on workflow", "id: extra\n        uses: ops/read\n        when: inputs.deep\n        retries: 1",
			"id: extra\n        uses: ops/sub\n        retries: 0", "only allowed on capability"},
		{"retries on gate", "id: extra\n        uses: ops/read\n        when: inputs.deep\n        retries: 1\n        with: {target: inputs.target}",
			"id: extra\n        uses: ops/check\n        retries: 1", "only allowed on capability"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text := strings.Replace(controls(controlsSteps), tc.before, tc.after, 1)
			if text == controls(controlsSteps) {
				t.Fatal("test did not change the manifest")
			}
			m, err := parse([]byte(text))
			if err == nil {
				err = resolve(Catalogue{m})
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
}

func TestControlsRetriesOnOtherKinds(t *testing.T) {
	for _, kind := range []string{"step", "specialist"} {
		text := strings.Replace(controls(controlsSteps), "id: extra\n        uses: ops/read", "id: extra\n        uses: ops/"+kind, 1)
		text = strings.Replace(text, "  - name: check\n", "  - name: "+kind+"\n    kind: "+kind+"\n    title: T\n    description: D\n    permissions: []\n    inputs:\n      target: {type: text, description: Target}\n  - name: check\n", 1)
		m, err := parse([]byte(text))
		if err == nil {
			err = resolve(Catalogue{m})
		}
		if err == nil || !strings.Contains(err.Error(), "only allowed on capability") {
			t.Fatalf("%s: %v", kind, err)
		}
		if _, err := together(t, strings.Replace(text, "        retries: 1\n", "", 1)); err != nil {
			t.Fatalf("conditional %s without retries: %v", kind, err)
		}
	}
}

func TestControlsOnlyInSteps(t *testing.T) {
	for _, tc := range []struct{ name, before, after string }{
		{"with value", "with: {target: inputs.target}\n      - id: extra", "with: {target: inputs.target, retries: 1}\n      - id: extra"},
		{"contribution", "title: Read", "retries: 1\n    title: Read"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text := strings.Replace(controls(controlsSteps), tc.before, tc.after, 1)
			if _, err := parse([]byte(text)); err == nil {
				t.Fatal("accepted retries outside a step")
			}
		})
	}
}
