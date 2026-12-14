// Package cli is the command tree of tracks.
package cli

import (
	"context"

	"github.com/spf13/cobra"
)

// ExitError carries a process exit code. When Err is nil, the command
// has already reported its output and main should exit without printing
// an extra "error:" line.
type ExitError struct {
	Code int
	Err  error
}

func (e *ExitError) Error() string {
	if e.Err == nil {
		return ""
	}
	return e.Err.Error()
}

func (e *ExitError) Unwrap() error { return e.Err }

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
		newReposCmd(),
		newPluginCmd(),
		newPromoteCmd(),
		newRestartCmd(),
		newUpdateCmd(version),
	)
	return root
}
