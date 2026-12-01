// Package cli is the command tree of tracks.
package cli

import (
	"context"

	"github.com/spf13/cobra"
)

// Execute runs the command tree with args; built is when the binary was
// built.
func Execute(ctx context.Context, args []string, version, built string) error {
	root := newRoot(version)
	root.AddCommand(newVersionCmd(version, built))
	root.SetArgs(args)
	return root.ExecuteContext(ctx)
}

func newRoot(version string) *cobra.Command {
	root := &cobra.Command{
		Use:           "tracks",
		Short:         "tracks — coding agents in parallel over git worktrees",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			return start(version)
		},
	}
	root.CompletionOptions.DisableDefaultCmd = true
	root.AddCommand(
		newPathsCmd(),
		newStopCmd(),
		newTracksWindowCmd(version),
		newPlatformCmd(version),
		newTrackwinCmd(),
		newQuickAccessCmd(),
		newPopupCmd(version),
		newDaemonCmd(version),
		newFooterCmd(),
		newHookCmd(),
		newReviewStreamCmd(),
		newTerminalCmd(),
		newNewCmd(),
		newPanesCmd(),
		newCloseCmd(),
		newSetupCmd(),
		newCheckCmd(),
		newUpCmd(),
		newDownCmd(),
		newLogsCmd(),
		newServersCmd(),
		newURLCmd(),
		newReportExitCmd(),
		newReviewCmd(),
		newTrainCmd(),
		newSideCmd(),
		newRelayCmd(),
		newDecideCmd(),
		newPRCmd(),
		newMergeCmd(),
		newRelayStationCmd(version),
		newMCPCmd(version),
		newAddRepoCmd(),
		newPluginCmd(),
		newPromoteCmd(),
		newRestartCmd(),
		newUpdateCmd(version),
	)
	return root
}
