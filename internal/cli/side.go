package cli

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/bluegardenproject/tracks/internal/review"
	"github.com/bluegardenproject/tracks/internal/rpc"
	"github.com/bluegardenproject/tracks/internal/side"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/tracks"
	"github.com/spf13/cobra"
)

func newSideCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "side",
		Short: "start, list, end and restart this track's side tracks",
		Long: "A side track is a Work track this track, its main track, starts to write code in parallel: its own " +
			"worktree, branch, window, agent, review and pull request. It joins this track's relay with a handle " +
			"of its own, reports there, and reads what this track sends it. Run inside a track: the main track " +
			"is $TRACKS_ID.",
		PersistentPreRunE: func(*cobra.Command, []string) error {
			if os.Getenv(review.EnvMarker) != "" {
				return fmt.Errorf("%w: side tracks are the track's", review.ErrAlreadyReviewing)
			}
			return nil
		},
	}
	cmd.AddCommand(newSideNewCmd(), newSideListCmd(), newSideModelsCmd(), newSideEndCmd(), newSideRestartCmd())
	return cmd
}

// sideNewFlags are tracks side new's flags.
type sideNewFlags struct {
	name, task, taskFile, engine, model, on, pr string
	repos                                       []string
}

func newSideNewCmd() *cobra.Command {
	var f sideNewFlags
	cmd := &cobra.Command{
		Use:   "new --task <text>",
		Short: "start a side track of this track",
		Long: "Opens a side track in the background, a Work track on this track's repos unless --repo names " +
			"others, and prints its name and its handle on the relay. The task is its prompt: its agent starts " +
			"from that alone. Without --on it branches from the repos' base and its pull request goes there; " +
			"--on stacks it on a track whose code it needs. A side track starts no side tracks of its own.",
		Args: func(c *cobra.Command, args []string) error {
			// Checked before the arguments are: a --pr that took the next
			// flag for its value leaves that flag's value as an argument.
			if c.Flags().Changed("pr") {
				if err := checkPRFlag(f.pr); err != nil {
					return err
				}
			}
			return cobra.NoArgs(c, args)
		},
		RunE: func(c *cobra.Command, _ []string) error {
			client, id, err := trackClient("side new")
			if err != nil {
				return err
			}
			task, err := readTask(c.InOrStdin(), f)
			if err != nil {
				return err
			}
			req, err := sideRequest(f, task)
			if err != nil {
				return err
			}
			req.Parent = id
			r, err := client.SideNew(c.Context(), rpc.CreateParams{Request: req},
				func(step string) { fmt.Fprintln(c.ErrOrStderr(), step) })
			if err != nil {
				return err
			}
			if r.PR != "" {
				_, err = fmt.Fprintln(c.OutOrStdout(), side.OpenedPR(r.Name, r.Side, r.PR, r.Repos))
				return err
			}
			_, err = fmt.Fprintln(c.OutOrStdout(), side.Opened(r.Name, r.Side, r.Repos, r.KeepDrafts))
			return err
		},
	}
	cmd.Flags().StringVar(&f.task, "task", "", "the side track's task")
	cmd.Flags().StringVar(&f.taskFile, "task-file", "", "read the task from a file, - for stdin")
	cmd.Flags().StringVar(&f.name, "name", "", "the side track's name (default: from the task)")
	cmd.Flags().StringSliceVar(&f.repos, "repo", nil, "a repo from the Repositories tab (`tracks repos` lists them): its name, GitHub owner/name or folder name; repeat it for several "+
		"(default: this track's)")
	cmd.Flags().StringVar(&f.on, "on", "", "stack it on this track's branch (track) or a side track's (its handle): "+
		"the repos they share branch from that one's pushed branch, and its pull request goes against it")
	cmd.Flags().StringVar(&f.pr, "pr", "", "take over an existing pull request: start on its head branch and own the PR")
	cmd.Flags().StringVar(&f.engine, "engine", "", "the agent CLI: one of `tracks side models`' (default: the one Settings picks for side tracks)")
	cmd.Flags().StringVar(&f.model, "model", "", "the model, with --engine; only those `tracks side models` lists")
	return cmd
}

// checkPRFlag is an error unless v, the value of --pr, is a pull request
// link.
func checkPRFlag(v string) error {
	if _, ok := track.ParsePR(strings.TrimSpace(v)); !ok {
		return fmt.Errorf("--pr expects a pull request link, got %s", v)
	}
	return nil
}

// readTask is the task from --task or --task-file.
func readTask(stdin io.Reader, f sideNewFlags) (string, error) {
	if f.task != "" && f.taskFile != "" {
		return "", errors.New("pass --task or --task-file, not both")
	}
	return readPrompt(stdin, newTrackFlags{prompt: f.task, promptFile: f.taskFile})
}

// sideRequest is the request tracks side new sends, its main track
// left to the caller.
func sideRequest(f sideNewFlags, task string) (tracks.Request, error) {
	switch {
	case strings.TrimSpace(task) == "":
		return tracks.Request{}, errors.New("a side track needs its task: pass --task or --task-file")
	case f.model != "" && f.engine == "":
		return tracks.Request{}, errors.New("--model needs --engine")
	case f.pr != "" && f.on != "":
		return tracks.Request{}, errors.New("--pr and --on can't be used together")
	}
	return tracks.Request{
		Kind: track.Work, Name: f.name, Repos: f.repos, Prompt: strings.TrimSpace(task),
		Engine: f.engine, Model: f.model, NoDraft: true, Side: true, On: f.on, PR: strings.TrimSpace(f.pr),
	}, nil
}

func newSideListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "list this track's side tracks: their handle, status, the questions they wait on and their pull requests",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			client, id, err := trackClient("side list")
			if err != nil {
				return err
			}
			sides, err := client.SideList(c.Context(), id)
			if err != nil {
				return err
			}
			return printSides(c.OutOrStdout(), sides)
		},
	}
}

func newSideModelsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "models",
		Short: "list the models a side track runs on: the default, and the others you may choose",
		Long: "Prints the engine and model side tracks run on unless `tracks side new` names others, and the pairs " +
			"you may name with --engine and --model: the ones the user allowed in Settings → Tracks. Another " +
			"model is for a cheaper or faster run of mechanical work; the default otherwise.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			client, _, err := trackClient("side models")
			if err != nil {
				return err
			}
			r, err := client.SideModels(c.Context())
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(c.OutOrStdout(), side.Models(r.Default, r.Allowed))
			return err
		},
	}
}

func newSideEndCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "end <handle>",
		Short: "end one of this track's side tracks",
		Long: "Ends a side track of this track, by its handle or a prefix only it has, as ending it on the " +
			"Station does: its window and agent close, and its worktree, branch and pull requests stay. The " +
			"Station still lists it, and the user can resume it there.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			client, id, err := trackClient("side end")
			if err != nil {
				return err
			}
			st, err := client.SideEnd(c.Context(), id, args[0])
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(c.OutOrStdout(), "Ended %s, @%s.\n", st.Name, st.Handle)
			return err
		},
	}
}

func newSideRestartCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "restart <handle>",
		Short: "start the agent of one of this track's side tracks again once it exited",
		Long: "Starts the agent of a side track of this track again, by its handle or a prefix only it has, " +
			"as tracks restart does for a track: in its pane, on the same session. Only once its agent exited; " +
			"Tracks tells this track on the relay when one does.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			client, id, err := trackClient("side restart")
			if err != nil {
				return err
			}
			st, err := client.SideRestart(c.Context(), id, args[0], func(step string) {
				fmt.Fprintln(c.ErrOrStderr(), step)
			})
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(c.OutOrStdout(), "Restarted %s, @%s.\n", st.Name, st.Handle)
			return err
		},
	}
}

// printSides writes side tracks as a table.
func printSides(w io.Writer, sides []rpc.SideTrack) error {
	if len(sides) == 0 {
		_, err := fmt.Fprintln(w, "No side tracks.")
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tHANDLE\tSTATUS\tWAITS FOR\tPR")
	for _, s := range sides {
		pr := s.PR
		if pr == "" {
			pr = "-"
		}
		if len(s.PRs) > 0 {
			pr += " " + strings.Join(s.PRs, " ")
		}
		fmt.Fprintf(tw, "%s\t@%s\t%s\t%s\t%s\n", s.Name, s.Handle, s.Status, cmp.Or(side.WaitsFor(s.Waits), "-"), pr)
	}
	return tw.Flush()
}
