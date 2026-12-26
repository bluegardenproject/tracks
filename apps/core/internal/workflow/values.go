package workflow

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

// checkContract rejects declarations the planner can't honour, so a catalogue
// that skipped resolution fails here instead of midway through a run.
func checkContract(c *protocol.Contribution) error {
	for _, name := range sorted(c.Inputs) {
		in := c.Inputs[name]
		switch in.Type {
		case "text", "url", "boolean":
			if len(in.Choices) > 0 || in.Default != "" {
				return fmt.Errorf("input %s: only choice inputs take choices and a default", label(name))
			}
		case "choice":
			if len(in.Choices) < 2 || in.Default != "" && !slices.Contains(in.Choices, in.Default) {
				return fmt.Errorf("input %s: expected two or more choices and a default among them", label(name))
			}
		default:
			return fmt.Errorf("input %s: unsupported type", label(name))
		}
	}
	for _, name := range sorted(c.Outputs) {
		switch c.Outputs[name].Type {
		case "text", "url", "boolean":
		default:
			return fmt.Errorf("output %s: unsupported type", label(name))
		}
	}
	switch c.Kind {
	case "gate":
		if c.Outputs["passed"].Type != "boolean" {
			return errors.New("a gate needs a boolean passed output")
		}
	case "workflow":
		if len(c.Steps) == 0 {
			return errors.New("a workflow needs steps")
		}
	case "capability", "specialist", "step":
	default:
		return fmt.Errorf("unknown contribution kind %q", c.Kind)
	}
	return nil
}

// callerInputs validates the values the caller supplied for the action.
func callerInputs(c *protocol.Contribution, given map[string]string) (map[string]value, error) {
	for _, name := range sorted(given) {
		if _, ok := c.Inputs[name]; !ok {
			return nil, fmt.Errorf("%w: unknown input %s", ErrInvalidInput, label(name))
		}
	}
	values := map[string]value{}
	for _, name := range sorted(c.Inputs) {
		in := c.Inputs[name]
		raw, ok := given[name]
		switch {
		case ok:
			if err := checkValue(in.Type, in.Choices, raw, maxInputBytes); err != nil {
				return nil, fmt.Errorf("%w: input %s %v", ErrInvalidInput, label(name), err)
			}
			values[name] = literal(raw)
		case required(in):
			return nil, fmt.Errorf("%w: input %s is required", ErrInvalidInput, label(name))
		}
	}
	values = fill(c, values)
	for name, v := range values {
		v.root = name
		values[name] = v
	}
	return values, nil
}

// fill applies the declared defaults to inputs that were not given.
func fill(c *protocol.Contribution, given map[string]value) map[string]value {
	values := make(map[string]value, len(c.Inputs))
	for name, in := range c.Inputs {
		switch v := given[name]; {
		case v.set:
			values[name] = v
		case in.Default != "":
			values[name] = literal(in.Default)
		}
	}
	return values
}

// checkValue validates one value without quoting it. Empty values are never valid:
// leave an optional input out instead.
func checkValue(typ string, choices []string, raw string, limit int) error {
	if strings.TrimSpace(raw) == "" {
		return errors.New("is empty")
	}
	if typ == "url" {
		limit = min(limit, maxURLBytes)
	}
	if len(raw) > limit {
		return fmt.Errorf("exceeds %d bytes", limit)
	}
	if !utf8.ValidString(raw) {
		return errors.New("isn't valid UTF-8")
	}
	for _, r := range raw {
		if unicode.IsControl(r) && (typ != "text" || r != '\n' && r != '\r' && r != '\t') {
			return errors.New("contains a control character")
		}
	}
	switch typ {
	case "text":
	case "boolean":
		if raw != "true" && raw != "false" {
			return errors.New("expected true or false")
		}
	case "choice":
		if !slices.Contains(choices, raw) {
			return errors.New("isn't one of the choices")
		}
	case "url":
		u, err := url.Parse(raw)
		scheme := ""
		if err == nil {
			scheme = strings.ToLower(u.Scheme)
		}
		if err != nil || scheme != "http" && scheme != "https" || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, " \\") {
			return errors.New("expected an http or https URL without credentials")
		}
	default:
		return errors.New("has an unsupported type")
	}
	return nil
}

// checkOutputs requires exactly the declared outputs, each of its declared type.
func checkOutputs(target *protocol.Contribution, out map[string]string) error {
	for _, name := range sorted(out) {
		if _, ok := target.Outputs[name]; !ok {
			return fmt.Errorf("undeclared output %s", label(name))
		}
	}
	for _, name := range sorted(target.Outputs) {
		raw, ok := out[name]
		if !ok {
			return fmt.Errorf("missing output %s", label(name))
		}
		if err := checkValue(target.Outputs[name].Type, nil, raw, maxOutputBytes); err != nil {
			return fmt.Errorf("output %s %v", label(name), err)
		}
	}
	return nil
}
