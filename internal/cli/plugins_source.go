package cli

import (
	"context"
	"fmt"
	"sync"

	"github.com/bluegardenproject/tracks/internal/plugin"
	"github.com/bluegardenproject/tracks/internal/plugins"
	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/ui/source"
)

// pluginsSource adapts plugins.Service for the Plugins tab.
type pluginsSource struct {
	svc plugins.Service
}

var _ source.Plugins = pluginsSource{}

func (p pluginsSource) List(ctx context.Context) ([]source.PluginEntry, error) {
	all, err := p.svc.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]source.PluginEntry, len(all))
	for i, e := range all {
		entry := source.PluginEntry{Plugin: e.Plugin, Approval: e.Approval}
		m, _, loadErr := plugin.Load(e.Dir)
		if loadErr != nil {
			entry.LoadErr = fmt.Errorf("couldn't read plugin.yaml: %w", loadErr)
		} else {
			entry.Engines = m.Engines
			entry.SettingsSchema = m.Settings
			stored, decErr := plugins.DecodeSettings(e.Settings)
			if decErr != nil {
				entry.LoadErr = fmt.Errorf("couldn't read settings: %w", decErr)
			} else {
				entry.Settings = plugin.ResolveSettings(m.Settings, stored)
			}
		}
		out[i] = entry
	}
	return out, nil
}

func (p pluginsSource) StartAdd(ctx context.Context, rawSource string) (*source.PendingPluginAdd, error) {
	src, err := plugins.ParseAddLine(rawSource)
	if err != nil {
		return nil, err
	}
	if src.Local != "" {
		if src.Local, err = absPath(src.Local); err != nil {
			return nil, err
		}
	}
	runCtx, cancel := context.WithCancel(ctx)
	propCh := make(chan plugins.Proposal, 1)
	decideCh := make(chan bool, 1)
	type addResult struct {
		plugin store.Plugin
		err    error
	}
	doneCh := make(chan addResult, 1)

	go func() {
		added, err := p.svc.Add(runCtx, src, func(prop plugins.Proposal) (bool, error) {
			select {
			case propCh <- prop:
			case <-runCtx.Done():
				return false, runCtx.Err()
			}
			select {
			case ok := <-decideCh:
				return ok, nil
			case <-runCtx.Done():
				return false, runCtx.Err()
			}
		})
		doneCh <- addResult{added, err}
	}()

	select {
	case prop := <-propCh:
		var once sync.Once
		var res addResult
		return &source.PendingPluginAdd{
			Proposal: prop,
			Decide: func(approve bool) (store.Plugin, error) {
				once.Do(func() {
					decideCh <- approve
					res = <-doneCh
					cancel()
				})
				return res.plugin, res.err
			},
		}, nil
	case res := <-doneCh:
		cancel()
		return nil, res.err
	}
}

func (p pluginsSource) StartUpdate(ctx context.Context, name string) (*source.PendingPluginUpdate, plugins.Change, error) {
	runCtx, cancel := context.WithCancel(ctx)
	changeCh := make(chan plugins.Change, 1)
	decideCh := make(chan bool, 1)
	type updateResult struct {
		change plugins.Change
		err    error
	}
	doneCh := make(chan updateResult, 1)

	go func() {
		ch, err := p.svc.Update(runCtx, name, func(c plugins.Change) (bool, error) {
			if !c.Ask {
				return true, nil
			}
			select {
			case changeCh <- c:
			case <-runCtx.Done():
				return false, runCtx.Err()
			}
			select {
			case ok := <-decideCh:
				return ok, nil
			case <-runCtx.Done():
				return false, runCtx.Err()
			}
		})
		doneCh <- updateResult{ch, err}
	}()

	select {
	case ch := <-changeCh:
		var once sync.Once
		var res updateResult
		return &source.PendingPluginUpdate{
			Change: ch,
			Decide: func(approve bool) (plugins.Change, error) {
				once.Do(func() {
					decideCh <- approve
					res = <-doneCh
					cancel()
				})
				return res.change, res.err
			},
		}, ch, nil
	case res := <-doneCh:
		cancel()
		return nil, res.change, res.err
	}
}

func (p pluginsSource) SetEnabled(ctx context.Context, name string, enabled bool) error {
	return p.svc.SetEnabled(ctx, name, enabled)
}

func (p pluginsSource) Remove(ctx context.Context, name string) error {
	return p.svc.Remove(ctx, name)
}

func (p pluginsSource) SaveSettings(ctx context.Context, name string, values map[string]any) error {
	return p.svc.SetSettings(ctx, name, values)
}
