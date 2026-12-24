package plugin

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"path/filepath"
	"slices"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

// Snapshot holds the original bytes separately from the public catalogue.
type Snapshot struct {
	protocol.Plugin
	Source []byte `json:"-"`
}

// Snapshots resolves the installed declarations, optionally with one local candidate.
// A candidate is read once; neither discovery nor restart depends on its directory.
func Snapshots(sources map[string][]byte, dir string) ([]Snapshot, error) {
	var cat Catalogue
	for _, name := range slices.Sorted(maps.Keys(sources)) {
		m, err := parse(sources[name])
		if err != nil {
			return nil, fmt.Errorf("installed plugin %s: %w", name, err)
		}
		if m.Name != name {
			return nil, fmt.Errorf("installed plugin %s has a different manifest name", name)
		}
		cat = append(cat, m)
	}
	var candidate string
	if dir != "" {
		if !filepath.IsAbs(dir) {
			return nil, fmt.Errorf("choose an absolute local plugin directory")
		}
		m, err := read(dir)
		if err != nil {
			return nil, err
		}
		if _, found := sources[m.Name]; found {
			return nil, fmt.Errorf("%s is already installed; remove it before replacing it", m.Name)
		}
		candidate = m.Name
		cat = append(cat, m)
	}
	if err := resolve(cat); err != nil {
		return nil, err
	}
	byName := make(map[string]manifest, len(cat))
	for _, m := range cat {
		byName[m.Name] = m
	}
	digests := map[string]string{}
	var digest func(string) string
	digest = func(name string) string {
		if d, ok := digests[name]; ok {
			return d
		}
		m := byName[name]
		h := sha256.New()
		fmt.Fprintf(h, "%x", sha256.Sum256(m.source))
		for _, dep := range slices.Sorted(maps.Keys(m.Requires)) {
			fmt.Fprint(h, digest(dep))
		}
		digests[name] = fmt.Sprintf("%x", h.Sum(nil))
		return digests[name]
	}
	var result []Snapshot
	for _, m := range cat {
		if candidate != "" && candidate != m.Name {
			continue
		}
		p := protocol.Plugin{
			PluginRef: protocol.PluginRef{Name: m.Name, Version: m.Version, Digest: digest(m.Name)},
			Requires:  m.Requires,
		}
		for _, c := range m.Contributions {
			item := protocol.Contribution{
				ID: c.ID, Kind: c.Kind, Title: c.Title, Description: c.Description,
				Category: c.Category, Keywords: c.Keywords, Exposure: c.Exposure,
				Permissions: c.Permissions, Outputs: c.Outputs, Steps: c.Steps,
				Inputs: map[string]protocol.PluginInput{},
			}
			for name, in := range c.Inputs {
				item.Inputs[name] = protocol.PluginInput{
					Type: in.Type, Description: in.Description, Optional: bool(in.Optional),
					Choices: in.Choices, Default: in.Default,
				}
			}
			p.Contributions = append(p.Contributions, item)
		}
		result = append(result, Snapshot{Plugin: p, Source: m.source})
	}
	return result, nil
}
