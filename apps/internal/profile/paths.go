// Package profile locates the v4 preview's files independently of v3.
package profile

import (
	"fmt"
	"os"
	"path/filepath"
)

type Paths struct {
	Config, State, Socket string
}

// Resolve only computes paths. Inspecting a preview must not create a profile.
func Resolve() (Paths, error) {
	config, state := os.Getenv("XDG_CONFIG_HOME"), os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(config) || !filepath.IsAbs(state) {
		home, err := os.UserHomeDir()
		if err != nil {
			return Paths{}, fmt.Errorf("find home directory: %w", err)
		}
		if !filepath.IsAbs(config) {
			config = filepath.Join(home, ".config")
		}
		if !filepath.IsAbs(state) {
			state = filepath.Join(home, ".local", "state")
		}
	}
	state = filepath.Join(state, "tracks-v4")
	return Paths{
		Config: filepath.Join(config, "tracks-v4"),
		State:  state,
		Socket: filepath.Join(state, "core.sock"),
	}, nil
}
