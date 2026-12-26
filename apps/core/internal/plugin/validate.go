package plugin

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

var (
	identifier = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)
	version    = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	condition  = regexp.MustCompile(`^inputs\.[a-z][a-z0-9-]{0,62}$`)
	permission = regexp.MustCompile(`^[a-z][a-z0-9-]*(\.[a-z][a-z0-9-]*)+$`)
)

func validate(m manifest) error {
	if m.Schema != "tracks/plugin@2" {
		return errors.New("expected schema: tracks/plugin@2")
	}
	if !identifier.MatchString(m.Name) || !version.MatchString(m.Version) {
		return errors.New("expected a lowercase plugin name and exact X.Y.Z version")
	}
	for _, name := range slices.Sorted(maps.Keys(m.Requires)) {
		if name == m.Name || !identifier.MatchString(name) || !version.MatchString(m.Requires[name]) {
			return fmt.Errorf("invalid dependency %q: require a different plugin at an exact X.Y.Z version", name)
		}
	}
	if len(m.Contributions) == 0 {
		return errors.New("expected at least one contribution")
	}
	seen := map[string]bool{}
	for _, c := range m.Contributions {
		if seen[c.Name] || !identifier.MatchString(c.Name) {
			return fmt.Errorf("invalid or duplicate contribution %q", c.Name)
		}
		seen[c.Name] = true
		if err := validateContribution(c); err != nil {
			return fmt.Errorf("%s/%s: %w", m.Name, c.Name, err)
		}
	}
	return nil
}

func validateContribution(c contribution) error {
	if strings.TrimSpace(c.Title) == "" || strings.TrimSpace(c.Description) == "" {
		return errors.New("title and description are required")
	}
	switch c.Kind {
	case "workflow":
		if c.Exposure != "" && c.Exposure != "internal" && c.Exposure != "action" {
			return errors.New("expected exposure: internal or action")
		}
		if len(c.Steps) == 0 || c.Permissions != nil {
			return errors.New("workflows require steps and derive permissions from them")
		}
	case "capability", "specialist", "step", "gate":
		if c.Exposure != "" || c.Steps != nil {
			return errors.New("only workflows declare exposure or steps")
		}
		if c.Permissions == nil {
			return errors.New("declare permissions explicitly, using [] for none")
		}
		if c.Kind == "gate" && c.Outputs["passed"].Type != "boolean" {
			return errors.New("a gate requires a boolean passed output")
		}
	default:
		return fmt.Errorf("unknown contribution kind %q", c.Kind)
	}
	if err := unique(c.Permissions, "permission", permission); err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(c.Inputs)) {
		in := c.Inputs[name]
		if !identifier.MatchString(name) || strings.TrimSpace(in.Description) == "" {
			return fmt.Errorf("input %q requires a valid name and description", name)
		}
		if in.Type == "choice" {
			if len(in.Choices) < 2 || in.Default != "" && !slices.Contains(in.Choices, in.Default) {
				return fmt.Errorf("input %q: expected at least two choices and a default from the choices if specified", name)
			}
			if err := unique(in.Choices, "choice", identifier); err != nil {
				return fmt.Errorf("input %q: %w", name, err)
			}
		} else if !valueType(in.Type) || in.Choices != nil || in.Default != "" {
			return fmt.Errorf("input %q: expected text, url, boolean or choice; only choice accepts choices and default", name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(c.Outputs)) {
		out := c.Outputs[name]
		if !identifier.MatchString(name) || !valueType(out.Type) || strings.TrimSpace(out.Description) == "" {
			return fmt.Errorf("output %q requires a valid name, type and description", name)
		}
		if (out.From != "") != (c.Kind == "workflow") {
			return fmt.Errorf("output %q: from is required on workflows and not allowed elsewhere", name)
		}
	}
	return nil
}

func valueType(t string) bool {
	return t == "text" || t == "url" || t == "boolean"
}

func unique(values []string, kind string, pattern *regexp.Regexp) error {
	seen := map[string]bool{}
	for _, value := range values {
		if !pattern.MatchString(value) || seen[value] {
			return fmt.Errorf("invalid or duplicate %s %q", kind, value)
		}
		seen[value] = true
	}
	return nil
}
