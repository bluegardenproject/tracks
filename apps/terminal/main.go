// Command tracks-v4 is the interactive client for a local Tracks Core.
package main

import (
	"errors"
	"os"
	"path/filepath"

	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/apps/internal/preview"
	"github.com/bluegardenproject/tracks/apps/internal/profile"
	"github.com/spf13/cobra"
)

func main() {
	preview.Main(&cobra.Command{
		Use:   "tracks-v4 [-- program [args...]]",
		Short: "Open Grand Central or start a program, starting local Core if needed",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 && cmd.ArgsLenAtDash() != 0 {
				return errors.New("use -- before the program to start")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, err := profile.Resolve()
			if err != nil {
				return err
			}
			dir, err := os.Getwd()
			if err != nil {
				return err
			}
			shell := os.Getenv("SHELL")
			if !filepath.IsAbs(shell) {
				shell = "/bin/sh"
			}
			if err := ensureCore(paths.Socket); err != nil {
				return err
			}
			m := &model{socket: paths.Socket, cwd: dir, shell: shell, launch: args}
			m.preferences = filepath.Join(paths.Config, "sidebar")
			m.readSidebar()
			_, err = tea.NewProgram(m, tea.WithContext(cmd.Context())).Run()
			return err
		},
	}, &cobra.Command{
		Use:   "stop-core",
		Short: "Stop this profile's Core without ending its sessions",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, err := profile.Resolve()
			if err != nil {
				return err
			}
			return stopCore(paths.Socket)
		},
	})
}
