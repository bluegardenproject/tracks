// Package plugin is what a plugin is: its manifest (plugin.yaml), the
// rules a manifest must follow, and what the user approves when
// installing one.
package plugin

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// File is the manifest's name in a plugin's folder.
const File = "plugin.yaml"

// The protocol version this Tracks speaks.
const (
	ProtocolMajor = 1
	ProtocolMinor = 5
)

// Engines a plugin may name; a manifest without engines is for all of
// them.
var Engines = []string{"claude", "cursor"}

// Component kinds.
const (
	Train = "train"
	Track = "track"
)

// Manifest is a plugin's plugin.yaml.
type Manifest struct {
	Protocol Version `yaml:"protocol"`
	Name     string  `yaml:"name"`
	// DisplayName is how people see the plugin: one line, up to
	// MaxDisplayName characters, any case and spaces (protocol 1.3). Without
	// it, the name.
	DisplayName string      `yaml:"display_name,omitempty"`
	Engines     []string    `yaml:"engines,omitempty"`
	Settings    []Setting   `yaml:"settings,omitempty"`
	Components  []Component `yaml:"components"`
}

// Label is the plugin as people see it: its display name, its name
// without one.
func (m Manifest) Label() string {
	if d := strings.TrimSpace(m.DisplayName); d != "" {
		return d
	}
	return m.Name
}

// Version is the protocol a manifest is written for, major.minor; a
// bare major means minor 0.
type Version struct {
	Major, Minor int
	Set          bool
}

func (v Version) String() string { return fmt.Sprintf("%d.%d", v.Major, v.Minor) }

// UnmarshalYAML reads 1, 1.2 or "1.2".
func (v *Version) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.ScalarNode {
		return &yaml.TypeError{Errors: []string{fmt.Sprintf("line %d: protocol is a version such as 1", n.Line)}}
	}
	major, minor, hasMinor := strings.Cut(strings.TrimSpace(n.Value), ".")
	var err error
	if v.Major, err = strconv.Atoi(major); err == nil && hasMinor {
		v.Minor, err = strconv.Atoi(minor)
	}
	if err != nil || v.Major < 0 || v.Minor < 0 {
		return &yaml.TypeError{Errors: []string{fmt.Sprintf("line %d: protocol %q isn't a version such as 1", n.Line, n.Value)}}
	}
	v.Set = true
	return nil
}

// Setting is one of the plugin's settings, drawn in the Plugins tab.
type Setting struct {
	Name string `yaml:"name"`
	// Type is string, bool or int.
	Type string `yaml:"type"`
	// Values, for a string, are the only ones it may take.
	Values  []string `yaml:"values,omitempty"`
	Default any      `yaml:"default,omitempty"`
	// Description is a line of plain text for the user in the Plugins
	// tab (protocol 1.2).
	Description string `yaml:"description,omitempty"`
}

// Component is a train or a track type the plugin brings. Some fields
// are for one kind only.
type Component struct {
	Kind     string    `yaml:"kind"`
	Name     string    `yaml:"name"`
	Brief    string    `yaml:"brief"`
	Context  []string  `yaml:"context,omitempty"` // context providers, code
	Defaults *Defaults `yaml:"defaults,omitempty"`

	// A track type's.
	Base    string   `yaml:"base,omitempty"`
	Trains  []string `yaml:"trains,omitempty"`
	Actions []string `yaml:"actions,omitempty"`

	// A train's.
	Lifecycle   string           `yaml:"lifecycle,omitempty"`
	Permissions string           `yaml:"permissions,omitempty"`
	Git         string           `yaml:"git,omitempty"` // read-only git, protocol 1.5
	Hosts       []string         `yaml:"hosts,omitempty"`
	MCP         []string         `yaml:"mcp,omitempty"` // MCP servers it ships, code
	RequiresMCP []MCPRequirement `yaml:"requires_mcp,omitempty"`
	Relay       *Relay           `yaml:"relay,omitempty"`
}

// MCPRequirement is an MCP server or claude.ai connector a train needs
// from the user, by the name `claude mcp list` prints. Tools limits the
// train to those tools of it, by the names the server lists; none means
// all of them. In plugin.yaml it is a plain name, or server and tools
// (protocol 1.4).
type MCPRequirement struct {
	Server string
	Tools  []string

	// mapped is set when plugin.yaml wrote the entry as a mapping.
	mapped bool
}

// Servers are the names of the servers reqs require.
func Servers(reqs []MCPRequirement) []string {
	out := make([]string, len(reqs))
	for i, r := range reqs {
		out[i] = r.Server
	}
	return out
}

// ToolLimits maps each required server that names tools to them.
func ToolLimits(reqs []MCPRequirement) map[string][]string {
	var out map[string][]string
	for _, r := range reqs {
		if r.Tools == nil {
			continue
		}
		if out == nil {
			out = map[string][]string{}
		}
		out[r.Server] = slices.Clone(r.Tools)
	}
	return out
}

// UnmarshalYAML reads a name, or a mapping of server and tools.
func (r *MCPRequirement) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		return n.Decode(&r.Server)
	case yaml.MappingNode:
		r.mapped = true
		var errs []string
		for i := 0; i+1 < len(n.Content); i += 2 {
			key, val := n.Content[i], n.Content[i+1]
			var err error
			switch key.Value {
			case "server":
				err = val.Decode(&r.Server)
			case "tools":
				err = val.Decode(&r.Tools)
				if err == nil && r.Tools == nil {
					r.Tools = []string{} // "tools:" with nothing is no tools, never all
				}
			default:
				errs = append(errs, fmt.Sprintf("line %d: field %s not found in type plugin.MCPRequirement", key.Line, key.Value))
			}
			var te *yaml.TypeError
			if errors.As(err, &te) {
				errs = append(errs, te.Errors...)
			} else if err != nil {
				return err
			}
		}
		if len(errs) > 0 {
			return &yaml.TypeError{Errors: errs}
		}
		return nil
	}
	return &yaml.TypeError{Errors: []string{fmt.Sprintf("line %d: a required MCP server is its name, or a mapping of server and tools", n.Line)}}
}

// Defaults are a component's default engine and model.
type Defaults struct {
	Engine string `yaml:"engine,omitempty"`
	Model  string `yaml:"model,omitempty"`
}

// Relay is what a train does on its track's relay.
type Relay struct {
	Sends      []string `yaml:"sends,omitempty"`
	Reads      bool     `yaml:"reads,omitempty"`
	Subscribes []string `yaml:"subscribes,omitempty"`
}

// Problem is what's wrong with one field of a manifest.
type Problem struct {
	Field   string // such as components[1].permissions; "" for the whole file
	Message string
}

func (p Problem) String() string {
	if p.Field == "" {
		return p.Message
	}
	return p.Field + ": " + p.Message
}

// Problems are every problem found in a manifest.
type Problems []Problem

func (ps Problems) Error() string {
	lines := make([]string, len(ps))
	for i, p := range ps {
		lines[i] = p.String()
	}
	if len(lines) == 1 {
		return "plugin.yaml: " + lines[0]
	}
	return "plugin.yaml has " + strconv.Itoa(len(lines)) + " problems:\n  " + strings.Join(lines, "\n  ")
}

// Parse reads and checks a manifest. Warnings are worth showing but
// don't stop the plugin; a manifest with problems returns Problems.
func Parse(data []byte) (Manifest, []string, error) {
	var m Manifest
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&m); err != nil {
		return Manifest{}, nil, decodeProblems(err, data)
	}
	warnings, problems := Check(m)
	if len(problems) > 0 {
		return Manifest{}, warnings, problems
	}
	return m, warnings, nil
}

var (
	unknownField = regexp.MustCompile(`field (\S+) not found in type \S+`)
	wrongType    = regexp.MustCompile("cannot unmarshal !!\\w+ (`[^`]*` )?into (\\S+)")
)

// typeWords says what a Go type is in a manifest's words.
func typeWords(goType string) string {
	switch {
	case goType == "bool":
		return "true or false"
	case goType == "int":
		return "a number"
	case goType == "string":
		return "text"
	case strings.HasPrefix(goType, "[]"):
		return "a list"
	}
	return "a mapping of fields"
}

// writtenFor reads the protocol a manifest says it is written for,
// ignoring everything else in it.
func writtenFor(data []byte) (Version, bool) {
	var head struct {
		Protocol Version `yaml:"protocol"`
	}
	if yaml.Unmarshal(data, &head) != nil {
		return Version{}, false
	}
	return head.Protocol, head.Protocol.Set
}

// decodeProblems words yaml's errors for a plugin's author. When the
// manifest is written for a newer protocol minor than this Tracks
// speaks, unknown fields are most likely its newer fields, so the first
// problem says to update Tracks.
func decodeProblems(err error, data []byte) error {
	var te *yaml.TypeError
	if !errors.As(err, &te) {
		if err.Error() == "EOF" {
			return Problems{{Message: "the file is empty"}}
		}
		return Problems{{Message: "isn't valid YAML: " + strings.TrimPrefix(err.Error(), "yaml: ")}}
	}
	var ps Problems
	if v, ok := writtenFor(data); ok && v.Major == ProtocolMajor && v.Minor > ProtocolMinor && slices.ContainsFunc(te.Errors, unknownField.MatchString) {
		ps = append(ps, Problem{Message: fmt.Sprintf(
			"needs a newer Tracks: it is written for protocol %s and this Tracks speaks %d.%d; update Tracks (the unknown fields below are probably new in %s)",
			v, ProtocolMajor, ProtocolMinor, v)})
	}
	for _, e := range te.Errors {
		e = unknownField.ReplaceAllString(e, "unknown field $1")
		e = wrongType.ReplaceAllStringFunc(e, func(s string) string {
			sub := wrongType.FindStringSubmatch(s)
			return sub[1] + "should be " + typeWords(sub[2])
		})
		ps = append(ps, Problem{Message: e})
	}
	return ps
}
