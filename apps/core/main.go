// Command tracks-core-v4 is the headless Tracks Core preview.
package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"github.com/bluegardenproject/tracks/apps/core/internal/core"
	"github.com/bluegardenproject/tracks/apps/core/internal/plugin"
	"github.com/bluegardenproject/tracks/apps/core/internal/supervisor"
	"github.com/bluegardenproject/tracks/apps/internal/preview"
	"github.com/bluegardenproject/tracks/apps/internal/profile"
	"github.com/spf13/cobra"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	plugins := &cobra.Command{Use: "plugin", Short: "Inspect Plugins v2 contracts"}
	plugins.AddCommand(&cobra.Command{
		Use:   "check DIR [DIR...]",
		Short: "Validate local plugin manifests and print the resolved JSON catalogue without running them",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			catalogue, err := plugin.Check(args...)
			if err != nil {
				return err
			}
			enc := json.NewEncoder(cmd.OutOrStdout())
			enc.SetIndent("", "  ")
			return enc.Encode(catalogue)
		},
	})
	preview.Main(&cobra.Command{Use: "tracks-core-v4", Short: "Tracks Core preview"}, plugins, newTeamCommand(ctx), &cobra.Command{
		Use:   "serve",
		Short: "Serve the local Tracks API in the foreground",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, err := profile.Resolve()
			if err != nil {
				return err
			}
			return core.Run(ctx, paths, cmd.OutOrStdout())
		},
	}, &cobra.Command{
		Use:    "host-session -- program [args...]",
		Hidden: true,
		Args:   cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return supervisor.Host(ctx, exec.Command(args[0], args[1:]...))
		},
	}, &cobra.Command{
		Use:   "supervise -- program [args...]",
		Short: "Run one program in a PTY and print its private socket path; interrupt to stop",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return supervisor.Run(ctx, cmd.OutOrStdout(), exec.Command(args[0], args[1:]...))
		},
	})
}
