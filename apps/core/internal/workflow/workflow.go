// Package workflow plans and runs the static workflows of a resolved plugin catalogue.
//
// Compile expands one action workflow into the ordered leaf invocations it
// makes: nested workflow calls are inlined, each repeated use gets its own
// path ID such as "core-review/fetch", and prerequisites (declared, or
// implied by a binding) decide the order. A step runs once its prerequisites
// are done and, among those, the one declared first goes first. Each leaf
// lists the leaves it waits for (Step.Needs): a step that needs or reads from
// a nested workflow waits for every leaf of that workflow, gates included, and
// every leaf of a nested workflow waits for what the call itself waits for.
// Plan.Run calls the supplied function for each leaf in plan order, one at a
// time. Plan.RunParallel calls it for independent leaves concurrently, up to a
// limit. Neither performs I/O or retries of its own.
//
// Only the catalogue passed to Compile is consulted. Values are checked
// against the declared input and output types, and error messages name
// fields and steps, never the values.
package workflow

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

const (
	maxDepth       = 8        // workflows on the call stack, the action included
	maxLeaves      = 256      // leaf invocations in one plan
	maxInstances   = 1024     // workflow and leaf step instances visited while expanding
	maxInputBytes  = 64 << 10 // a caller-supplied text value
	maxOutputBytes = 1 << 20  // a text value returned by a step
	maxURLBytes    = 2048
)

var (
	// ErrInvalidInput marks caller-supplied inputs that don't fit the workflow's contract.
	ErrInvalidInput = errors.New("invalid workflow input")
	// ErrLimit marks a workflow that nests too deeply or expands to too many steps.
	ErrLimit = errors.New("workflow limit exceeded")
	// ErrStepFailed marks a step whose invocation returned an error; the cause is unwrapped, not printed.
	ErrStepFailed = errors.New("step failed")
	// ErrInvalidOutput marks outputs that are missing, undeclared or of the wrong type.
	ErrInvalidOutput = errors.New("invalid step output")
	// ErrGateFailed marks a gate whose passed output is false.
	ErrGateFailed = errors.New("gate did not pass")
	// ErrSkip is returned by an invocation to skip an optional operation. Only a leaf that
	// isn't a gate, that no other leaf waits for and that no workflow output uses may skip.
	ErrSkip = errors.New("step skipped")
	// ErrPending is returned by an invocation of a gate that waits for a human decision.
	// Only a gate that no other leaf waits for may return it. The run finishes the other
	// work, then returns ErrPending and no outputs.
	ErrPending = errors.New("gate is waiting for a decision")
)

var (
	identifier = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)
	qualified  = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}/[a-z][a-z0-9-]{0,62}$`)
)

// Step is one leaf invocation: a capability, specialist, step or gate.
// ID is the path of step IDs from the action, for example "core-review/fetch".
// Needs lists the IDs of the leaves that must finish first, explicit and implied
// by bindings, in plan order. Sources maps each bound input to its producer:
// "inputs.<key>" for an input of the action or "<leaf ID>.<output>" for the
// output of another leaf. Inputs left to their step's own default are absent.
type Step struct {
	ID      string
	Target  protocol.Contribution
	Needs   []string
	Sources map[string]string
}

// Plan lists the leaf invocations in execution order, gates included.
// Only Compile creates a runnable Plan.
type Plan struct {
	Steps []Step
	prog  *program
}

type entry struct {
	c *protocol.Contribution
	p *protocol.Plugin
}

// ref names one output of the leaf at index leaf.
type ref struct {
	leaf int
	name string
}

// value is a workflow value: absent, known now, or the output of an earlier leaf.
type value struct {
	set     bool
	dynamic bool
	text    string
	root    string // the action input this literal came from, if any
	src     ref
}

type leaf struct {
	id      string
	target  protocol.Contribution
	fixed   map[string]string
	refs    map[string]ref
	roots   map[string]string
	needs   []int // indexes of earlier leaves
	sources map[string]string
}

type program struct {
	leaves  []leaf
	outputs map[string]ref
}

// Compile plans the action workflow id with the given inputs against plugins,
// the resolved and enabled catalogue. Nothing outside plugins is consulted and
// the result doesn't alias it.
func Compile(plugins []protocol.Plugin, id string, inputs map[string]string) (Plan, error) {
	cat, err := index(plugins)
	if err != nil {
		return Plan{}, err
	}
	if !qualified.MatchString(id) {
		return Plan{}, errors.New("invalid workflow ID, expected plugin/name")
	}
	root, ok := cat[id]
	if !ok {
		return Plan{}, fmt.Errorf("unknown workflow %q", id)
	}
	if root.c.Kind != "workflow" || root.c.Exposure != "action" {
		return Plan{}, fmt.Errorf("%s is not an action workflow", id)
	}
	if err := checkContract(root.c); err != nil {
		return Plan{}, fmt.Errorf("%s: %w", id, err)
	}
	given, err := callerInputs(root.c, inputs)
	if err != nil {
		return Plan{}, err
	}
	e := &expander{cat: cat}
	outs, err := e.workflow(root, "", nil, given, nil)
	if err != nil {
		return Plan{}, err
	}
	prog := &program{leaves: e.leaves, outputs: map[string]ref{}}
	for name, v := range outs {
		prog.outputs[name] = v.src
	}
	for i := range prog.leaves {
		prog.leaves[i].sources = prog.sources(i)
	}
	plan := Plan{prog: prog}
	for i := range prog.leaves {
		plan.Steps = append(plan.Steps, prog.step(i))
	}
	return plan, nil
}

func index(plugins []protocol.Plugin) (map[string]entry, error) {
	cat := map[string]entry{}
	for i := range plugins {
		p := &plugins[i]
		for j := range p.Contributions {
			c := &p.Contributions[j]
			if !qualified.MatchString(c.ID) || !strings.HasPrefix(c.ID, p.Name+"/") {
				return nil, fmt.Errorf("contribution %q doesn't belong to plugin %q", c.ID, p.Name)
			}
			if _, dup := cat[c.ID]; dup {
				return nil, fmt.Errorf("duplicate contribution %q", c.ID)
			}
			cat[c.ID] = entry{c, p}
		}
	}
	return cat, nil
}

func literal(text string) value { return value{set: true, text: text} }

func required(in protocol.PluginInput) bool { return !in.Optional && in.Default == "" }

// label quotes an identifier and hides anything else, so error text can't carry caller data.
func label(name string) string {
	if identifier.MatchString(name) {
		return strconv.Quote(name)
	}
	return "<invalid name>"
}

func sorted[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }

func clone(c protocol.Contribution) protocol.Contribution {
	c.Keywords = slices.Clone(c.Keywords)
	c.Permissions = slices.Clone(c.Permissions)
	c.Outputs = maps.Clone(c.Outputs)
	if c.Inputs != nil {
		inputs := make(map[string]protocol.PluginInput, len(c.Inputs))
		for name, in := range c.Inputs {
			in.Choices = slices.Clone(in.Choices)
			inputs[name] = in
		}
		c.Inputs = inputs
	}
	if c.Steps != nil {
		steps := make([]protocol.PluginStep, len(c.Steps))
		for i, s := range c.Steps {
			s.With = maps.Clone(s.With)
			s.Needs = slices.Clone(s.Needs)
			steps[i] = s
		}
		c.Steps = steps
	}
	return c
}
