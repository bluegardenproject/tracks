package train

import (
	"slices"
	"strings"

	"github.com/bluegardenproject/tracks/internal/plugin"
)

// Kind is a kind of train a track can start: the built-in reviewer or
// a train component from an enabled, approved plugin.
type Kind struct {
	// Name is "reviewer" for the built-in reviewer, or "<plugin>/<train>"
	// for a plugin train.
	Name          string
	BuiltIn       bool
	Plugin        string
	Display       string // the plugin's display name; its name without one
	Component     string
	Dir           string // plugin folder, "" for built-in
	Lifecycle     string // "one-shot" or "long-running"
	Permissions   string // "read", "commands" or "write"
	Git           string // "", "read" or "pr": read-only git for a read train (protocol 1.5)
	Brief         string // relative path inside Dir
	Engines       []string
	DefaultEngine string
	DefaultModel  string
	RequiresMCP   []plugin.MCPRequirement
	Settings      []plugin.Setting
	Relay         *plugin.Relay
}

// BuiltInReviewer is the built-in reviewer train kind.
func BuiltInReviewer() Kind {
	return Kind{
		Name:        string(Reviewer),
		BuiltIn:     true,
		Lifecycle:   "one-shot",
		Permissions: "read",
	}
}

// KindName is the registry name for a plugin's train component:
// "<plugin>/<train>".
func KindName(pluginName, compName string) string {
	return pluginName + "/" + compName
}

// ParseKindName splits "<plugin>/<train>" into plugin and component
// names. ok is false when name isn't two non-empty parts.
func ParseKindName(name string) (pluginName, compName string, ok bool) {
	p, c, found := strings.Cut(name, "/")
	if !found || p == "" || c == "" || strings.Contains(c, "/") {
		return "", "", false
	}
	return p, c, true
}

// KindsFromPlugin returns every train component of m, whose folder is
// dir, as Kind entries.
func KindsFromPlugin(dir string, m plugin.Manifest) []Kind {
	var out []Kind
	for _, c := range m.Components {
		if c.Kind != plugin.Train {
			continue
		}
		k := Kind{
			Name:        KindName(m.Name, c.Name),
			Plugin:      m.Name,
			Display:     m.Label(),
			Component:   c.Name,
			Dir:         dir,
			Lifecycle:   c.Lifecycle,
			Permissions: c.Permissions,
			Git:         c.Git,
			Brief:       c.Brief,
			Engines:     slices.Clone(m.Engines),
			RequiresMCP: cloneRequirements(c.RequiresMCP),
			Settings:    slices.Clone(m.Settings),
			Relay:       c.Relay,
		}
		if c.Defaults != nil {
			k.DefaultEngine = c.Defaults.Engine
			k.DefaultModel = c.Defaults.Model
		}
		out = append(out, k)
	}
	return out
}

// Prefix is the handle prefix for instances of k: "reviewer" for the
// built-in reviewer, or the component's name (normalized to satisfy
// CheckPrefix) for a plugin train.
func (k Kind) Prefix() string {
	if k.BuiltIn {
		return Reviewer.Prefix()
	}
	p := strings.TrimRight(k.Component, "-")
	if len(p) > MaxPrefix {
		p = strings.TrimRight(p[:MaxPrefix], "-")
	}
	if CheckPrefix(p) != nil {
		p = "t-" + p
		if len(p) > MaxPrefix {
			p = strings.TrimRight(p[:MaxPrefix], "-")
		}
	}
	return p
}

// ReadsRelay reports whether k's manifest lets it read its relay.
func (k Kind) ReadsRelay() bool {
	return k.Relay != nil && k.Relay.Reads
}

// CanSend reports whether k's manifest lets it send kind on the relay.
func (k Kind) CanSend(kind string) bool {
	return k.Relay != nil && slices.Contains(k.Relay.Sends, kind)
}

// ResolveEngine picks the engine and model for k: its manifest default,
// then its only listed engine, then trackEngine if allowed, else claude.
func (k Kind) ResolveEngine(trackEngine string) (engine, model string) {
	model = k.DefaultModel
	if k.DefaultEngine != "" {
		return k.DefaultEngine, model
	}
	if len(k.Engines) == 1 {
		return k.Engines[0], model
	}
	if trackEngine != "" && (len(k.Engines) == 0 || slices.Contains(k.Engines, trackEngine)) {
		return trackEngine, model
	}
	if len(k.Engines) > 0 {
		return k.Engines[0], model
	}
	return "claude", model
}

// Registry is the set of available train kinds: the built-in reviewer
// plus enabled, approved plugin trains.
type Registry struct {
	kinds []Kind
}

// NewRegistry builds a Registry with the built-in reviewer and extra
// plugin kinds.
func NewRegistry(extra ...Kind) Registry {
	kinds := make([]Kind, 0, 1+len(extra))
	kinds = append(kinds, BuiltInReviewer())
	kinds = append(kinds, extra...)
	return Registry{kinds: kinds}
}

// All returns every kind in the registry.
func (r Registry) All() []Kind {
	return slices.Clone(r.kinds)
}

// Lookup returns the kind named name.
func (r Registry) Lookup(name string) (Kind, bool) {
	for _, k := range r.kinds {
		if k.Name == name {
			return k, true
		}
	}
	return Kind{}, false
}

func cloneRequirements(reqs []plugin.MCPRequirement) []plugin.MCPRequirement {
	out := slices.Clone(reqs)
	for i := range out {
		out[i].Tools = slices.Clone(out[i].Tools)
	}
	return out
}
