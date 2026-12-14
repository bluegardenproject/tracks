// Command tracks-core-v4 is the headless Tracks Core preview.
package main

import (
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"github.com/bluegardenproject/tracks/apps/core/internal/supervisor"
	"github.com/bluegardenproject/tracks/apps/internal/preview"
	"github.com/spf13/cobra"
)

func main() {
	preview.Main("tracks-core-v4", "Tracks Core preview", &cobra.Command{
		Use:   "supervise -- program [args...]",
		Short: "Run one program in a PTY and print its private socket path; interrupt to stop",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
			defer stop()
			return supervisor.Run(ctx, cmd.OutOrStdout(), exec.Command(args[0], args[1:]...))
		},
	})
}
