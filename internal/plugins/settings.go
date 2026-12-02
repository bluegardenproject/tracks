package plugins

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/bluegardenproject/tracks/internal/plugin"
)

// Settings returns the effective settings for the installed plugin
// called name: stored values validated against its manifest, with
// manifest defaults filling in the rest. A later step hands this map
// to a plugin's train or context provider.
func (s Service) Settings(ctx context.Context, name string) (map[string]any, error) {
	p, err := s.find(ctx, name)
	if err != nil {
		return nil, err
	}
	m, _, err := plugin.Load(p.Dir)
	if err != nil {
		return nil, err
	}
	stored, err := DecodeSettings(p.Settings)
	if err != nil {
		return nil, fmt.Errorf("%s's settings: %w", name, err)
	}
	return plugin.ResolveSettings(m.Settings, stored), nil
}

// SetSettings validates values against the manifest of the plugin
// called name and stores them.
func (s Service) SetSettings(ctx context.Context, name string, values map[string]any) error {
	p, err := s.find(ctx, name)
	if err != nil {
		return err
	}
	m, _, err := plugin.Load(p.Dir)
	if err != nil {
		return err
	}
	checked, err := plugin.ValidateSettings(m.Settings, values)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(checked)
	if err != nil {
		return err
	}
	return s.Store.SetPluginSettings(ctx, name, string(raw))
}

// DecodeSettings unmarshals a stored JSON settings object; empty text
// returns an empty map.
func DecodeSettings(raw string) (map[string]any, error) {
	if raw == "" {
		return map[string]any{}, nil
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = map[string]any{}
	}
	return out, nil
}
