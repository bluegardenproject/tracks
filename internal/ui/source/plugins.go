package source

import (
	"context"

	"github.com/bluegardenproject/tracks/internal/plugin"
	"github.com/bluegardenproject/tracks/internal/plugins"
	"github.com/bluegardenproject/tracks/internal/store"
)

// PluginEntry is an installed plugin with its approval, manifest
// details and resolved settings for the Plugins tab.
type PluginEntry struct {
	store.Plugin
	Approval       plugin.Approval
	Engines        []string         // from manifest; empty means all engines
	SettingsSchema []plugin.Setting // from manifest
	Settings       map[string]any   // resolved values (stored + defaults)
	LoadErr        error            // non-nil when plugin.yaml couldn't be read
}

// PendingPluginAdd is an install waiting for the user to approve or
// decline. Decide must be called once so staging is cleaned up.
type PendingPluginAdd struct {
	Proposal plugins.Proposal
	Decide   func(approve bool) (store.Plugin, error)
}

// PendingPluginUpdate is an update waiting for the user to approve or
// decline. Decide must be called once so staging is cleaned up.
type PendingPluginUpdate struct {
	Change plugins.Change
	Decide func(approve bool) (plugins.Change, error)
}

// Plugins manages installed plugins for the Plugins tab.
type Plugins interface {
	List(ctx context.Context) ([]PluginEntry, error)
	StartAdd(ctx context.Context, rawSource string) (*PendingPluginAdd, error)
	StartUpdate(ctx context.Context, name string) (*PendingPluginUpdate, plugins.Change, error)
	SetEnabled(ctx context.Context, name string, enabled bool) error
	Remove(ctx context.Context, name string) error
	SaveSettings(ctx context.Context, name string, values map[string]any) error
}
