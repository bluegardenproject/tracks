package plugin

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

// Snapshot holds the original bytes separately from the public catalogue.
type Snapshot struct {
	protocol.Plugin
	Source []byte `json:"-"`
}

// Snapshots resolves the installed declarations, optionally with one local candidate.
// A candidate is read once; neither discovery nor restart depends on its directory.
func Snapshots(sources map[string]Source, dir string) ([]Snapshot, error) {
	if dir == "" {
		return resolveSources(sources, manifest{}, Source{})
	}
	if !filepath.IsAbs(dir) {
		return nil, fmt.Errorf("choose an absolute local plugin directory")
	}
	m, err := read(dir)
	if err != nil {
		return nil, err
	}
	return withCandidate(sources, m, Source{Data: m.source}, "")
}

func GitCandidate(sources map[string]Source, src Source, replace string) (Snapshot, error) {
	m, err := parse(src.Data)
	if err != nil {
		return Snapshot{}, err
	}
	items, err := withCandidate(sources, m, src, replace)
	if err != nil {
		return Snapshot{}, err
	}
	return items[0], nil
}

func withCandidate(sources map[string]Source, m manifest, src Source, replace string) ([]Snapshot, error) {
	if replace != "" && replace != m.Name {
		return nil, fmt.Errorf("expected an update for %s, got %s", replace, m.Name)
	}
	if _, found := sources[m.Name]; found && replace == "" {
		return nil, fmt.Errorf("%s is already installed; remove it before replacing it", m.Name)
	}
	return resolveSources(sources, m, src)
}

// Both versions have already passed the exact X.Y.Z manifest check.
func Newer(next, current string) bool {
	old := strings.Split(current, ".")
	for i, n := range strings.Split(next, ".") {
		if len(n) != len(old[i]) {
			return len(n) > len(old[i])
		}
		if n != old[i] {
			return n > old[i]
		}
	}
	return false
}

func resolveSources(sources map[string]Source, candidate manifest, src Source) ([]Snapshot, error) {
	var cat Catalogue
	if candidate.Name != "" {
		cat = append(cat, candidate)
	}
	for _, name := range slices.Sorted(maps.Keys(sources)) {
		if name == candidate.Name {
			continue
		}
		m, err := parse(sources[name].Data)
		if err != nil {
			return nil, fmt.Errorf("installed plugin %s: %w", name, err)
		}
		if m.Name != name {
			return nil, fmt.Errorf("installed plugin %s has a different manifest name", name)
		}
		cat = append(cat, m)
	}
	if err := resolve(cat); err != nil {
		return nil, err
	}
	source := func(name string) Source {
		if name == candidate.Name {
			return src
		}
		return sources[name]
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
		if src := source(name); src.Git != "" {
			fmt.Fprintf(h, "\x00%s\x00%s\x00", src.Git, src.Commit)
		}
		for _, dep := range slices.Sorted(maps.Keys(m.Requires)) {
			fmt.Fprint(h, digest(dep))
		}
		digests[name] = fmt.Sprintf("%x", h.Sum(nil))
		return digests[name]
	}
	var result []Snapshot
	for _, m := range cat {
		if candidate.Name != "" && candidate.Name != m.Name {
			continue
		}
		p := protocol.Plugin{
			PluginRef: protocol.PluginRef{Name: m.Name, Version: m.Version, Digest: digest(m.Name), Git: source(m.Name).Git, Commit: source(m.Name).Commit},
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
