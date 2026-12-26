package plugin

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Catalogue is a resolved set of contracts, not a list of enabled actions.
type Catalogue []manifest

func Check(dirs ...string) (Catalogue, error) {
	if len(dirs) == 0 {
		return nil, errors.New("expected at least one plugin directory")
	}
	var plugins Catalogue
	for _, dir := range dirs {
		m, err := read(dir)
		if err != nil {
			return nil, err
		}
		plugins = append(plugins, m)
	}
	if err := resolve(plugins); err != nil {
		return nil, err
	}
	return plugins, nil
}

func resolve(plugins Catalogue) error {
	slices.SortFunc(plugins, func(a, b manifest) int { return strings.Compare(a.Name, b.Name) })
	versions := map[string]string{}
	entries := map[string]*contribution{}
	for _, m := range plugins {
		if _, found := versions[m.Name]; found {
			return fmt.Errorf("duplicate plugin %q; supply one version per plugin", m.Name)
		}
		versions[m.Name] = m.Version
		for i := range m.Contributions {
			c := &m.Contributions[i]
			c.ID = m.Name + "/" + c.Name
			entries[c.ID] = c
		}
	}

	dependencies := graph{}
	for _, m := range plugins {
		dependencies[m.Name] = slices.Sorted(maps.Keys(m.Requires))
		for _, name := range dependencies[m.Name] {
			want, got := m.Requires[name], versions[name]
			if got == "" {
				return fmt.Errorf("%s requires missing plugin %s@%s", m.Name, name, want)
			}
			if got != want {
				return fmt.Errorf("%s requires %s@%s, found %s", m.Name, name, want, got)
			}
		}
	}
	if _, err := dependencies.order(); err != nil {
		return fmt.Errorf("plugin dependencies: %w", err)
	}

	calls := graph{}
	for _, m := range plugins {
		for i := range m.Contributions {
			c := &m.Contributions[i]
			if c.Kind == "workflow" {
				if err := bind(m, i, entries); err != nil {
					return fmt.Errorf("%s: %w", c.ID, err)
				}
				if c.Exposure == "" {
					c.Exposure = "internal"
				}
			}
			for _, s := range c.Steps {
				calls[c.ID] = append(calls[c.ID], s.Uses)
			}
		}
	}
	order, err := calls.order()
	if err != nil {
		return fmt.Errorf("workflow calls: %w", err)
	}
	for _, id := range order {
		c := entries[id]
		if c.Kind != "workflow" {
			continue
		}
		requested := map[string]bool{}
		for _, target := range calls[id] {
			for _, p := range entries[target].Permissions {
				requested[p] = true
			}
		}
		c.Permissions = slices.Sorted(maps.Keys(requested))
		if c.Permissions == nil {
			c.Permissions = []string{}
		}
	}
	return nil
}

func bind(m manifest, index int, entries map[string]*contribution) error {
	c := &m.Contributions[index]
	targets := map[string]*contribution{}
	for _, s := range c.Steps {
		if !identifier.MatchString(s.ID) || s.ID == "inputs" || targets[s.ID] != nil {
			return fmt.Errorf("invalid, reserved or duplicate step ID %q", s.ID)
		}
		target := entries[s.Uses]
		if target == nil {
			return fmt.Errorf("step %s: unknown contribution %q, expected plugin/name", s.ID, s.Uses)
		}
		owner, _, _ := strings.Cut(s.Uses, "/")
		if owner != m.Name && m.Requires[owner] == "" {
			return fmt.Errorf("step %s: %s is not a direct dependency", s.ID, owner)
		}
		targets[s.ID] = target
	}
	needs := graph{}
	for i := range c.Steps {
		s := &c.Steps[i]
		if err := bindStep(s, c.Inputs, targets); err != nil {
			return fmt.Errorf("step %s: %w", s.ID, err)
		}
		needs[s.ID] = s.Needs
	}
	if _, err := needs.order(); err != nil {
		return fmt.Errorf("step dependencies: %w", err)
	}
	for i, s := range c.Steps {
		if err := bindControls(s, m.retries[[2]int{index, i}], c, targets); err != nil {
			return fmt.Errorf("step %s: %w", s.ID, err)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(c.Outputs)) {
		out := c.Outputs[name]
		if outputType(targets, out.From) != out.Type {
			return fmt.Errorf("output %s: expected a %s step output at %q", name, out.Type, out.From)
		}
	}
	return nil
}

// bindControls checks when and retries once every step's dependencies are known.
func bindControls(s step, explicitRetries bool, c *contribution, targets map[string]*contribution) error {
	kind := targets[s.ID].Kind
	if (s.Retries != 0 || explicitRetries) && kind != "capability" {
		return fmt.Errorf("retries are only allowed on capability steps, not %s", kind)
	}
	if s.When == "" {
		return nil
	}
	_, key, _ := strings.Cut(s.When, ".")
	in, ok := c.Inputs[key]
	if !condition.MatchString(s.When) || !ok {
		return fmt.Errorf("when: unknown workflow input %q", s.When)
	}
	if in.Type != "boolean" || bool(in.Optional) {
		return fmt.Errorf("when: %s must be a required boolean input", s.When)
	}
	if kind == "gate" || kind == "workflow" {
		return fmt.Errorf("when: a %s cannot be conditional", kind)
	}
	for _, other := range c.Steps {
		if slices.Contains(other.Needs, s.ID) {
			return fmt.Errorf("when: step %s needs this conditional step", other.ID)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(c.Outputs)) {
		if id, _, _ := strings.Cut(c.Outputs[name].From, "."); id == s.ID {
			return fmt.Errorf("when: output %s exports this conditional step", name)
		}
	}
	return nil
}

func (in input) required() bool {
	return !bool(in.Optional) && in.Default == ""
}

func bindStep(s *step, inputs map[string]input, targets map[string]*contribution) error {
	needs := map[string]bool{}
	for _, id := range s.Needs {
		if targets[id] == nil || needs[id] {
			return fmt.Errorf("unknown or duplicate prerequisite %q", id)
		}
		needs[id] = true
	}
	expected := targets[s.ID].Inputs
	for _, name := range slices.Sorted(maps.Keys(expected)) {
		in := expected[name]
		if _, ok := s.With[name]; !ok && in.required() {
			return fmt.Errorf("missing required input %q for %s", name, s.Uses)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(s.With)) {
		want, ok := expected[name]
		if !ok {
			return fmt.Errorf("unknown input %q for %s", name, s.Uses)
		}
		ref := s.With[name]
		source, key, _ := strings.Cut(ref, ".")
		if source == "inputs" {
			in := inputs[key]
			if in.Type != want.Type || !slices.Equal(in.Choices, want.Choices) ||
				bool(in.Optional) && in.Default == "" && want.required() {
				return fmt.Errorf("input %s: missing or incompatible workflow input %q", name, ref)
			}
		} else {
			if outputType(targets, ref) != want.Type {
				return fmt.Errorf("input %s: expected a %s step output at %q", name, want.Type, ref)
			}
			needs[source] = true
		}
	}
	s.Needs = slices.Sorted(maps.Keys(needs))
	return nil
}

func outputType(targets map[string]*contribution, ref string) string {
	id, key, _ := strings.Cut(ref, ".")
	if target := targets[id]; target != nil {
		return target.Outputs[key].Type
	}
	return ""
}

// Edges point from a consumer to its prerequisites. Visit each prerequisite first.
type graph map[string][]string

func (g graph) order() ([]string, error) {
	var order, stack []string
	done := map[string]bool{}
	active := map[string]int{}
	var visit func(string) error
	visit = func(id string) error {
		if done[id] {
			return nil
		}
		if i, ok := active[id]; ok {
			return fmt.Errorf("cycle: %s", strings.Join(append(stack[i:], id), " → "))
		}
		active[id] = len(stack)
		stack = append(stack, id)
		for _, dep := range g[id] {
			if err := visit(dep); err != nil {
				return err
			}
		}
		delete(active, id)
		stack = stack[:len(stack)-1]
		done[id] = true
		order = append(order, id)
		return nil
	}
	for _, id := range slices.Sorted(maps.Keys(g)) {
		if err := visit(id); err != nil {
			return nil, err
		}
	}
	return order, nil
}
