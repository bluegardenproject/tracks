package cli

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/bluegardenproject/tracks/internal/check"
	"github.com/bluegardenproject/tracks/internal/rpc"
	"github.com/bluegardenproject/tracks/internal/tracks"
	"github.com/spf13/cobra"
)

// checkAgain tells a caller stopped before the result what to do.
const checkAgain = "If this is stopped before the result comes, run the same check again: " +
	"it waits for the run under way instead of starting another."

func newCheckCmd() *cobra.Command {
	var list bool
	var repo string
	cmd := &cobra.Command{
		Use:   "check [name] [-- args...]",
		Short: "run one of the checks this track's repos declare, or all of them",
		Long: "Runs a check the user declared in the repo's settings, such as its tests or its linter, in a pane of " +
			"the track's window, outside the agent's sandbox, and waits for it: at most " +
			fmtDuration(tracks.CheckTimeout) + ". It prints how it went, the last lines of its output and where the whole " +
			"log is, and fails when the check failed. Without a name it runs every check in turn. Arguments after " +
			"-- go to a check whose command takes them, each quoted. " + checkAgain + " " +
			"Run inside a track: the track is $TRACKS_ID.",
		Args: cobra.ArbitraryArgs,
		RunE: func(c *cobra.Command, args []string) error {
			name, rest, err := checkArgs(args, c.ArgsLenAtDash())
			if err != nil {
				return err
			}
			client, id, err := trackClient("check")
			if err != nil {
				return err
			}
			if list {
				if name != "" || len(rest) > 0 {
					return errors.New("--list takes no check")
				}
				checks, err := client.Checks(c.Context(), id)
				if err != nil {
					return err
				}
				if repo != "" {
					checks = slices.DeleteFunc(checks, func(ch tracks.RepoCheck) bool { return ch.Repo != repo })
					if len(checks) == 0 {
						return fmt.Errorf("this track has no checks in a repo named %s", repo)
					}
				}
				return listChecks(c.OutOrStdout(), checks)
			}
			results, err := client.Check(c.Context(), rpc.CheckParams{ID: id, Name: name, Repo: repo, Args: rest})
			if err != nil {
				return err
			}
			if _, err := io.WriteString(c.OutOrStdout(), formatChecks(results)); err != nil {
				return err
			}
			if failed := failedChecks(results); len(failed) > 0 {
				return fmt.Errorf("check %s didn't pass", strings.Join(failed, ", "))
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&list, "list", false, "list the checks, their commands and whether they take arguments")
	cmd.Flags().StringVar(&repo, "repo", "", "only the checks of this repo, when the track has several")
	return cmd
}

// checkArgs splits tracks check's arguments into the check's name and
// its own arguments, which come after --.
func checkArgs(args []string, dash int) (string, []string, error) {
	switch {
	case len(args) == 0:
		return "", nil, nil
	case dash == 0:
		return "", args, nil
	case dash < 0 && len(args) == 1, dash == 1:
		return args[0], args[1:], nil
	}
	return "", nil, errors.New("give one check, and its arguments after --: tracks check <name> -- <args>")
}

// formatChecks says how each run went: its state, the command, the end
// of its output and where all of it is.
func formatChecks(results []tracks.CheckResult) string {
	var b strings.Builder
	for i, r := range results {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "Check %s in %s: %s\n", r.Name, r.Repo, checkOutcome(r))
		if r.Joined {
			b.WriteString("It was already running; this waited for that run.\n")
		}
		fmt.Fprintf(&b, "$ %s\n", r.Command)
		if len(r.Tail) == 0 {
			b.WriteString("(no output)\n")
		} else {
			fmt.Fprintf(&b, "--- its last %d lines ---\n%s\n", len(r.Tail), strings.Join(r.Tail, "\n"))
		}
		fmt.Fprintf(&b, "--- full log: %s\n", r.Log)
	}
	return b.String()
}

func checkOutcome(r tracks.CheckResult) string {
	switch r.State {
	case tracks.CheckPassed:
		return "passed in " + fmtDuration(r.Took)
	case tracks.CheckFailed:
		return fmt.Sprintf("failed (exit %d) after %s; its pane stays open", r.Code, fmtDuration(r.Took))
	case tracks.CheckTimedOut:
		return "timed out after " + fmtDuration(r.Took) + ", so Tracks stopped it"
	case tracks.CheckGone:
		return "stopped after " + fmtDuration(r.Took) + ": its pane closed before it finished"
	}
	return r.State
}

func fmtDuration(d time.Duration) string {
	d = d.Round(time.Second)
	m, sec := int(d/time.Minute), int(d%time.Minute/time.Second)
	switch {
	case d < time.Second:
		return "under a second"
	case m == 0:
		return fmt.Sprintf("%ds", sec)
	case sec == 0:
		return fmt.Sprintf("%dm", m)
	}
	return fmt.Sprintf("%dm%ds", m, sec)
}

func failedChecks(results []tracks.CheckResult) []string {
	var out []string
	for _, r := range results {
		if r.State != tracks.CheckPassed {
			out = append(out, r.Name+" in "+r.Repo)
		}
	}
	return out
}

// listChecks prints a line per check: its name and repo, whether it
// takes arguments, and its command.
func listChecks(out io.Writer, checks []tracks.RepoCheck) error {
	if len(checks) == 0 {
		_, err := fmt.Fprintln(out, "This track's repos have no checks. The user adds them in each repo's settings, in the Repositories tab.")
		return err
	}
	for _, c := range checks {
		args := "takes no arguments"
		if c.TakesArgs {
			args = "takes arguments at " + check.Args
		}
		if _, err := fmt.Fprintf(out, "%s (%s, %s): %s\n", c.Name, c.Repo, args, c.Command); err != nil {
			return err
		}
	}
	return nil
}
