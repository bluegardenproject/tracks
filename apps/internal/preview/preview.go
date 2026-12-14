// Package preview provides the diagnostics common to the v4 executables.
package preview

import (
	"fmt"
	"os"

	"github.com/bluegardenproject/tracks/apps/internal/profile"
	"github.com/bluegardenproject/tracks/packages/protocol"
	"github.com/spf13/cobra"
)

func Main(name, description string, commands ...*cobra.Command) {
	root := &cobra.Command{
		Use:          name,
		Short:        description,
		Version:      fmt.Sprintf("4.0.0-dev (API %d)", protocol.Version),
		SilenceUsage: true,
	}
	root.CompletionOptions.DisableDefaultCmd = true
	root.AddCommand(commands...)
	root.AddCommand(&cobra.Command{
		Use:   "paths",
		Short: "Show the local preview paths without creating them",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := profile.Resolve()
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "config  %s\nstate   %s\nsocket  %s\n", p.Config, p.State, p.Socket)
			return err
		},
	})
	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}
