package plugin

import (
	"slices"
	"strings"
	"testing"
)

const investigation = `schema: tracks/plugin@2
name: investigation
version: 1.2.3
requires: {logs: 1.0.0}
contributions:
  - name: correlate
    kind: step
    title: Correlate errors
    description: Compare errors across two sources
    permissions: []
    inputs:
      errors: {type: text, description: Errors to compare}
    outputs:
      report: {type: text, description: Findings}
  - name: investigate
    kind: workflow
    title: Investigate incident
    description: Compare errors in production and staging
    inputs:
      service: {type: text, description: Service to investigate}
    steps:
      - id: compare
        uses: investigation/correlate
        needs: [staging]
        with: {errors: production.errors}
      - id: production
        uses: logs/query
        with: {service: inputs.service}
      - id: staging
        uses: logs/query
        with: {service: inputs.service}
    outputs:
      findings: {type: text, description: Incident summary, from: compare.report}
`

const logs = minimal + `    inputs:
      service: {type: text, description: Service name}
    outputs:
      errors: {type: text, description: Error events}
`

func together(t *testing.T, texts ...string) (Catalogue, error) {
	t.Helper()
	var cat Catalogue
	for _, text := range texts {
		m, err := parse([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		cat = append(cat, m)
	}
	return cat, resolve(cat)
}

func TestInvestigation(t *testing.T) {
	cat, err := together(t, logs, investigation)
	if err != nil {
		t.Fatal(err)
	}
	c := cat[0].Contributions[1]
	if c.ID != "investigation/investigate" || c.Exposure != "internal" ||
		!slices.Equal(c.Permissions, []string{"logs.read"}) ||
		!slices.Equal(c.Steps[0].Needs, []string{"production", "staging"}) ||
		len(c.Steps[1].Needs)+len(c.Steps[2].Needs) != 0 {
		t.Fatalf("wrong dependencies or permissions: %+v", c)
	}
}

func TestRequirements(t *testing.T) {
	for _, tc := range []struct {
		name    string
		plugins []string
		want    string
	}{
		{"missing", []string{investigation}, "missing plugin logs@1.0.0"},
		{"duplicate", []string{logs, logs}, "duplicate plugin"},
		{"wrong version", []string{investigation, strings.Replace(logs, "1.0.0", "1.0.1", 1)}, "requires logs@1.0.0, found 1.0.1"},
		{"undeclared", []string{strings.Replace(investigation, "requires: {logs: 1.0.0}", "", 1), logs}, "direct dependency"},
		{"cycle", []string{investigation, logs + "requires: {investigation: 1.2.3}\n"}, "investigation → logs → investigation"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := together(t, tc.plugins...); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
}

func TestBrokenSteps(t *testing.T) {
	for _, tc := range []struct{ name, before, after, want string }{
		{"target", "logs/query", "logs/other", "unknown contribution"},
		{"duplicate step", "id: staging", "id: compare", "duplicate step"},
		{"reserved step", "id: staging", "id: inputs", "reserved"},
		{"need", "[staging]", "[missing]", "prerequisite"},
		{"self cycle", "[staging]", "[compare]", "cycle"},
		{"data cycle", "id: production", "id: production\n        needs: [compare]", "compare → production → compare"},
		{"workflow recursion", "id: staging\n        uses: logs/query", "id: staging\n        uses: investigation/investigate", "workflow calls: cycle"},
		{"unknown input", "service: inputs.service", "service: inputs.service, extra: inputs.service", "unknown input"},
		{"required", "with: {service: inputs.service}", "", "missing required input"},
		{"missing source", "inputs.service", "inputs.missing", "incompatible"},
		{"optional", "type: text, description: Service", "type: text, optional: true, description: Service", "incompatible"},
		{"type mismatch", "type: text, description: Service", "type: url, description: Service", "incompatible"},
		{"missing step output", "production.errors", "production.missing", "expected a text step output"},
		{"missing export", "compare.report", "compare.missing", "output findings"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text := strings.Replace(investigation, tc.before, tc.after, 1)
			if _, err := together(t, text, logs); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
}

func TestDeliveryChoice(t *testing.T) {
	field := "type: choice, description: Delivery, choices: [none, draft, ready], default: draft"
	leaf := `schema: tracks/plugin@2
name: github
version: 1.0.0
contributions:
  - name: deliver
    kind: capability
    title: Deliver work
    description: Prepare a pull request if requested
    permissions: [github.pull-requests.write]
    inputs:
      pull-request: {` + field + `}
`
	feature := `schema: tracks/plugin@2
name: feature
version: 1.0.0
requires: {github: 1.0.0}
contributions:
  - name: implement
    title: Implement a feature
    description: Implement and verify a feature
    kind: workflow
    inputs:
      mode: {` + field + `}
    steps:
      - id: deliver
        uses: github/deliver
        with: {pull-request: inputs.mode}
`
	if _, err := together(t, feature, leaf); err != nil {
		t.Fatal(err)
	}
	if _, err := together(t, strings.Replace(feature, "draft, ready", "draft, other", 1), leaf); err == nil {
		t.Fatal("accepted conflicting delivery options")
	}
}
