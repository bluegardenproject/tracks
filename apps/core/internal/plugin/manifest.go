// Package plugin checks declarative plugin contracts without installing or running them.
package plugin

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"unicode"

	"golang.org/x/sys/unix"
	"gopkg.in/yaml.v3"
)

type manifest struct {
	Schema        string            `json:"schema"`
	Name          string            `json:"name"`
	Version       string            `json:"version"`
	Requires      map[string]string `json:"requires,omitempty"`
	Contributions []contribution    `json:"contributions"`
}

type contribution struct {
	ID          string            `yaml:"-" json:"id"`
	Name        string            `json:"name"`
	Kind        string            `json:"kind"`
	Title       string            `json:"title"`
	Description string            `json:"description"`
	Category    string            `json:"category,omitempty"`
	Keywords    []string          `json:"keywords,omitempty"`
	Exposure    string            `json:"exposure,omitempty"`
	Inputs      map[string]input  `json:"inputs,omitempty"`
	Outputs     map[string]output `json:"outputs,omitempty"`
	Permissions []string          `json:"permissions"`
	Steps       []step            `json:"steps,omitempty"`
}

type input struct {
	Type        string   `json:"type"`
	Description string   `json:"description"`
	Optional    optional `json:"optional,omitempty"`
	Choices     []string `json:"choices,omitempty"`
	Default     string   `json:"default,omitempty"`
}

type optional bool

func (o *optional) UnmarshalYAML(n *yaml.Node) error {
	if n.Tag != "!!bool" {
		return fmt.Errorf("line %d: optional must be a boolean", n.Line)
	}
	return n.Decode((*bool)(o))
}

type output struct {
	Type        string `json:"type"`
	Description string `json:"description"`
	From        string `json:"from,omitempty"`
}

type step struct {
	ID    string            `json:"id"`
	Uses  string            `json:"uses"`
	With  map[string]string `json:"with,omitempty"`
	Needs []string          `json:"needs,omitempty"`
}

const maxBytes = 128 << 10

func read(dir string) (manifest, error) {
	path := filepath.Join(dir, "plugin.yaml")
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return manifest{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return manifest{}, err
	}
	if !info.Mode().IsRegular() {
		return manifest{}, fmt.Errorf("%s: expected a regular file", path)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return manifest{}, err
	}
	m, err := parse(data)
	if err != nil {
		return manifest{}, fmt.Errorf("%s: %w", path, err)
	}
	return m, nil
}

func parse(data []byte) (manifest, error) {
	if len(data) > maxBytes {
		return manifest{}, errors.New("manifest exceeds 128 KiB")
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := decoder.Decode(&doc); err != nil {
		return manifest{}, fmt.Errorf("expected a YAML document: %w", err)
	}
	if err := checkNode(&doc, 0, ""); err != nil {
		return manifest{}, err
	}
	if err := decoder.Decode(new(yaml.Node)); err != io.EOF {
		return manifest{}, errors.New("expected exactly one YAML document")
	}
	// KnownFields applies to typed decoding, after rejecting aliases and merges.
	decoder = yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	var m manifest
	if err := decoder.Decode(&m); err != nil {
		return manifest{}, err
	}
	return m, validate(m)
}

func checkNode(n *yaml.Node, depth int, key string) error {
	if depth > 16 || n.Anchor != "" || n.Kind == yaml.AliasNode || n.Style&yaml.TaggedStyle != 0 {
		return fmt.Errorf("line %d: nesting, anchor, alias or explicit tag not supported", n.Line)
	}
	if n.Kind == yaml.ScalarNode {
		if n.Tag != "!!str" && !(key == "optional" && n.Tag == "!!bool") {
			return fmt.Errorf("line %d: expected a string, got %s", n.Line, n.Tag)
		}
		for _, r := range n.Value {
			if unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control) {
				return fmt.Errorf("line %d: expected single-line text without control characters", n.Line)
			}
		}
	}
	for i, child := range n.Content {
		field := ""
		if n.Kind == yaml.MappingNode && i%2 == 1 {
			field = n.Content[i-1].Value
		}
		if err := checkNode(child, depth+1, field); err != nil {
			return err
		}
	}
	return nil
}
