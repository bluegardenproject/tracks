package workflow

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

type expander struct {
	cat       map[string]entry
	leaves    []leaf
	instances int
}

// workflow inlines one workflow call. path prefixes the IDs of its leaves and
// stack holds the workflows being expanded, outermost first, and after holds
// the leaves every leaf of this call waits for. It returns the workflow's
// outputs as references to leaf outputs.
func (e *expander) workflow(w entry, path string, stack []string, in map[string]value, after []int) (map[string]value, error) {
	c := w.c
	if slices.Contains(stack, c.ID) {
		return nil, fmt.Errorf("recursive workflow call: %s", strings.Join(append(slices.Clone(stack), c.ID), " → "))
	}
	if len(stack) >= maxDepth {
		return nil, fmt.Errorf("%w: workflows nest more than %d deep", ErrLimit, maxDepth)
	}
	if len(c.Steps) > maxInstances {
		return nil, fmt.Errorf("%w: %s has more than %d steps", ErrLimit, c.ID, maxInstances)
	}
	stack = append(slices.Clone(stack), c.ID)

	order, err := schedule(c)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", c.ID, err)
	}
	targets := map[string]entry{}
	for _, s := range c.Steps {
		t, ok := e.cat[s.Uses]
		if !ok {
			return nil, fmt.Errorf("%s: step %s uses %q, which isn't in the catalogue", c.ID, s.ID, s.Uses)
		}
		if pin, ok := w.p.Requires[t.p.Name]; t.p != w.p && (!ok || pin != t.p.Version) {
			return nil, fmt.Errorf("%s: step %s uses %s, which isn't a direct dependency at its pinned version", c.ID, s.ID, t.p.Name)
		}
		if err := checkContract(t.c); err != nil {
			return nil, fmt.Errorf("%s: %w", t.c.ID, err)
		}
		targets[s.ID] = t
	}

	results := map[string]map[string]value{}
	spans := map[string][2]int{} // the leaves each step expanded to
	for _, i := range order {
		s := c.Steps[i]
		if e.instances++; e.instances > maxInstances {
			return nil, fmt.Errorf("%w: expands to more than %d step instances", ErrLimit, maxInstances)
		}
		t := targets[s.ID]
		given, err := bindings(c, s, targets, in, results)
		if err != nil {
			return nil, fmt.Errorf("%s: step %s: %w", c.ID, s.ID, err)
		}
		given = fill(t.c, given)
		deps := dependencies(s, spans, after)
		if t.c.Kind == "workflow" {
			first := len(e.leaves)
			outs, err := e.workflow(t, path+s.ID+"/", stack, given, deps)
			if err != nil {
				return nil, err
			}
			spans[s.ID] = [2]int{first, len(e.leaves)}
			results[s.ID] = outs
			continue
		}
		idx := len(e.leaves)
		if idx >= maxLeaves {
			return nil, fmt.Errorf("%w: more than %d leaf steps", ErrLimit, maxLeaves)
		}
		l := leaf{id: path + s.ID, target: clone(*t.c), fixed: map[string]string{}, refs: map[string]ref{}, roots: map[string]string{}, needs: deps}
		for name, v := range given {
			switch {
			case v.dynamic:
				l.refs[name] = v.src
			default:
				l.fixed[name] = v.text
				if v.root != "" {
					l.roots[name] = v.root
				}
			}
		}
		e.leaves = append(e.leaves, l)
		spans[s.ID] = [2]int{idx, idx + 1}
		outs := map[string]value{}
		for name := range t.c.Outputs {
			outs[name] = value{set: true, dynamic: true, src: ref{idx, name}}
		}
		results[s.ID] = outs
	}

	outs := map[string]value{}
	for _, name := range sorted(c.Outputs) {
		out := c.Outputs[name]
		source, key, _ := strings.Cut(out.From, ".")
		t, ok := targets[source]
		if !ok || t.c.Outputs[key].Type != out.Type {
			return nil, fmt.Errorf("%s: output %s: expected a %s step output at %q", c.ID, label(name), out.Type, out.From)
		}
		outs[name] = results[source][key]
	}
	return outs, nil
}

// dependencies returns, in order, the leaves a step waits for: after, plus every
// leaf of each step it needs or reads from. A workflow call stands for all its leaves.
func dependencies(s protocol.PluginStep, spans map[string][2]int, after []int) []int {
	set := map[int]bool{}
	for _, j := range after {
		set[j] = true
	}
	add := func(id string) {
		for j := spans[id][0]; j < spans[id][1]; j++ {
			set[j] = true
		}
	}
	for _, id := range s.Needs {
		add(id)
	}
	for _, from := range s.With {
		if owner, _, _ := strings.Cut(from, "."); owner != "inputs" {
			add(owner)
		}
	}
	return slices.Sorted(maps.Keys(set))
}

// bindings resolves a step's with map against the workflow's inputs and the
// outputs of earlier steps. Defaults are applied by the caller.
func bindings(c *protocol.Contribution, s protocol.PluginStep, targets map[string]entry, in map[string]value, results map[string]map[string]value) (map[string]value, error) {
	want := targets[s.ID].c.Inputs
	given := map[string]value{}
	for _, name := range sorted(s.With) {
		target, ok := want[name]
		if !ok {
			return nil, fmt.Errorf("unknown input %s for %s", label(name), s.Uses)
		}
		owner, key, _ := strings.Cut(s.With[name], ".")
		if owner == "inputs" {
			have, ok := c.Inputs[key]
			if !ok || have.Type != target.Type || !slices.Equal(have.Choices, target.Choices) ||
				have.Optional && have.Default == "" && required(target) {
				return nil, fmt.Errorf("input %s: missing or incompatible workflow input", label(name))
			}
			if v := in[key]; v.set {
				given[name] = v
			}
			continue
		}
		t, ok := targets[owner]
		if !ok || t.c.Outputs[key].Type != target.Type {
			return nil, fmt.Errorf("input %s: expected a %s step output", label(name), target.Type)
		}
		given[name] = results[owner][key]
	}
	for _, name := range sorted(want) {
		if _, ok := given[name]; !ok && required(want[name]) {
			return nil, fmt.Errorf("missing required input %s for %s", label(name), s.Uses)
		}
	}
	return given, nil
}

// schedule orders a workflow's steps. A step waits for its declared needs and
// for every step whose output it reads; otherwise declaration order decides.
// It returns indexes into c.Steps.
func schedule(c *protocol.Contribution) ([]int, error) {
	index := map[string]int{}
	for i, s := range c.Steps {
		if !identifier.MatchString(s.ID) || s.ID == "inputs" {
			return nil, fmt.Errorf("invalid or reserved step ID %s", label(s.ID))
		}
		if _, dup := index[s.ID]; dup {
			return nil, fmt.Errorf("duplicate step ID %s", label(s.ID))
		}
		index[s.ID] = i
	}
	needs := make([][]int, len(c.Steps))
	for i, s := range c.Steps {
		deps := map[int]bool{}
		for _, id := range s.Needs {
			j, ok := index[id]
			if !ok {
				return nil, fmt.Errorf("step %s needs unknown step %s", s.ID, label(id))
			}
			deps[j] = true
		}
		for _, name := range sorted(s.With) {
			if owner, _, _ := strings.Cut(s.With[name], "."); owner != "inputs" {
				j, ok := index[owner]
				if !ok {
					return nil, fmt.Errorf("step %s reads an output of unknown step %s", s.ID, label(owner))
				}
				deps[j] = true
			}
		}
		for j := range deps {
			needs[i] = append(needs[i], j)
		}
	}
	done := make([]bool, len(c.Steps))
	order := make([]int, 0, len(c.Steps))
	for len(order) < len(c.Steps) {
		next := -1
		for i := range c.Steps {
			if !done[i] && !slices.ContainsFunc(needs[i], func(j int) bool { return !done[j] }) {
				next = i
				break
			}
		}
		if next < 0 {
			var stuck []string
			for i, s := range c.Steps {
				if !done[i] {
					stuck = append(stuck, s.ID)
				}
			}
			return nil, fmt.Errorf("step dependencies form a cycle among %s", strings.Join(stuck, ", "))
		}
		done[next] = true
		order = append(order, next)
	}
	return order, nil
}
