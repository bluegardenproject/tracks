package cli

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/bluegardenproject/tracks/internal/platform"
	"github.com/bluegardenproject/tracks/internal/review"
	"github.com/bluegardenproject/tracks/internal/rpc"
	"github.com/bluegardenproject/tracks/internal/tmux"
	"github.com/bluegardenproject/tracks/internal/trackwin"
	"github.com/spf13/cobra"
)

func newTrainCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "train",
		Short: "start, list, show and end this track's trains",
		Long: "Trains are agents a track hands tasks to, each in a tmux session of its own that the user " +
			"opens in an overlay: the built-in reviewer (started with tracks review) and trains from enabled " +
			"plugins (started with tracks train start <plugin>/<train>). Run inside a track: the track is " +
			"$TRACKS_ID, or the one whose window holds the pane.",
	}
	cmd.AddCommand(newTrainStartCmd(), newTrainKindsCmd(), newTrainListCmd(), newTrainShowCmd(), newTrainEndCmd())
	return cmd
}

func newTrainStartCmd() *cobra.Command {
	var task, taskFile, title, pr string
	cmd := &cobra.Command{
		Use:   "start <plugin>/<train>",
		Short: "start a plugin train on this track",
		Long:  "Starts an instance of the named plugin train (e.g. datadog/investigate) on this track with the given task.",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if os.Getenv(review.EnvMarker) != "" || os.Getenv("TRACKS_TRAIN") != "" {
				return fmt.Errorf("%w: a train doesn't start trains", review.ErrAlreadyReviewing)
			}
			body, err := readTrainTask(c.InOrStdin(), task, taskFile)
			if err != nil {
				return err
			}
			client, id, err := trainClient("train start")
			if err != nil {
				return err
			}
			started, err := client.TrainStart(c.Context(), id, args[0], body, title, pr)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(c.OutOrStdout(), "Started @%s (%s on %s).\n", started.Handle, started.Kind, started.Engine)
			return err
		},
	}
	cmd.Flags().StringVar(&task, "task", "", "the train's task")
	cmd.Flags().StringVar(&taskFile, "task-file", "", "read the task from a file, - for stdin")
	cmd.Flags().StringVar(&pr, "pr", "", "a GitHub pull request link: a checkout of its head, with its base fetched, whoever's it is, is what the train reads and its git works on; the train runs in an empty folder (its repo must be on the Repositories tab)")
	cmd.Flags().StringVar(&title, "title", "", "a short name for what this train is for, with the ticket key when there is one (up to 60 characters); the train's handle is made from it")
	return cmd
}

func readTrainTask(stdin io.Reader, task, taskFile string) (string, error) {
	if task != "" && taskFile != "" {
		return "", errors.New("pass either --task or --task-file, not both")
	}
	if taskFile != "" {
		var (
			b   []byte
			err error
		)
		if taskFile == "-" {
			b, err = io.ReadAll(stdin)
		} else {
			b, err = os.ReadFile(taskFile)
		}
		if err != nil {
			return "", err
		}
		task = string(b)
	}
	if strings.TrimSpace(task) == "" {
		return "", errors.New("give the train a task with --task or --task-file")
	}
	return task, nil
}

func newTrainKindsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "kinds",
		Short: "list the plugin trains this track can start",
		Long: "Lists the trains of the enabled, approved plugins as <plugin>/<train>, which tracks train start takes, " +
			"with the MCP servers each one covers. Read when you run it, so a plugin added or removed shows at once. " +
			"The reviewer isn't listed: tracks review starts it.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			client, id, err := trainClient("train kinds")
			if err != nil {
				return err
			}
			kinds, err := client.TrainKinds(c.Context(), id)
			if err != nil {
				return err
			}
			_, err = io.WriteString(c.OutOrStdout(), formatTrainKinds(kinds))
			return err
		},
	}
}

// formatTrainKinds lists kinds, one per paragraph: the name train_start
// takes, the plugin and what it runs as, and the MCP servers it covers.
func formatTrainKinds(kinds []rpc.TrainKind) string {
	if len(kinds) == 0 {
		return "No plugin trains can be started: no plugin with a train is installed, enabled and approved.\n"
	}
	var b strings.Builder
	for i, k := range kinds {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(k.Name + "\n")
		line := "plugin: " + k.Plugin
		if k.Lifecycle != "" {
			line += ", " + k.Lifecycle
		}
		b.WriteString("  " + line + "\n")
		if len(k.RequiresMCP) > 0 {
			b.WriteString("  covers MCP servers: " + strings.Join(k.RequiresMCP, ", ") + "\n")
		}
	}
	return b.String()
}

func newTrainListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "list this track's trains, their agents and status",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			client, id, err := trainClient("train list")
			if err != nil {
				return err
			}
			trains, err := client.TrainList(c.Context(), id)
			if err != nil {
				return err
			}
			return printTrains(c.OutOrStdout(), trains)
		},
	}
}

func newTrainEndCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "end <name>",
		Short: "end one of this track's trains and close its session",
		Long:  "Ends the train tracks train list names, and closes its session. Ending the reviewer ends its review.",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if os.Getenv(review.EnvMarker) != "" || os.Getenv("TRACKS_TRAIN") != "" {
				return fmt.Errorf("%w: a train doesn't end trains", review.ErrAlreadyReviewing)
			}
			client, id, err := trainClient("train end")
			if err != nil {
				return err
			}
			if err := client.TrainEnd(c.Context(), id, args[0]); err != nil {
				return err
			}
			_, err = fmt.Fprintf(c.OutOrStdout(), "Ended %s.\n", args[0])
			return err
		},
	}
}

// labelOf is t's label when it has one of its own, "" when it would only
// repeat its handle.
func labelOf(t rpc.Train) string {
	if t.Label == t.Handle {
		return ""
	}
	return t.Label
}

// printTrains writes trains as a table: name, agent, what it runs on,
// status and outcome, and the checkout a reviewer reviews.
func printTrains(w io.Writer, trains []rpc.Train) error {
	if len(trains) == 0 {
		_, err := fmt.Fprintln(w, "No trains on this track.")
		return err
	}
	targets := slices.ContainsFunc(trains, func(t rpc.Train) bool { return t.Target != "" })
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	labels := slices.ContainsFunc(trains, func(t rpc.Train) bool { return labelOf(t) != "" })
	head := "NAME\tAGENT\tON\tSTATUS"
	if targets {
		head += "\tREVIEWS"
	}
	if labels {
		head += "\tLABEL"
	}
	fmt.Fprintln(tw, head)
	for _, t := range trains {
		status := t.Status
		if t.Outcome != "" {
			status += ", " + t.Outcome
		}
		on := t.Engine
		if on == "" {
			on = "-"
		}
		line := t.Handle + "\t" + t.Agent + "\t" + on + "\t" + status
		if targets {
			line += "\t" + cmp.Or(t.Target, "-")
		}
		if labels {
			line += "\t" + cmp.Or(labelOf(t), "-")
		}
		fmt.Fprintln(tw, line)
	}
	return tw.Flush()
}

// trainClient is trackClient, for the train commands the user runs too:
// in a track's terminal, where $TRACKS_ID isn't set, the track is the
// one whose window holds the pane.
func trainClient(command string) (rpc.Client, string, error) {
	id, err := trainTrack(command, "")
	if err != nil {
		return rpc.Client{}, "", err
	}
	paths, err := platform.Resolve()
	if err != nil {
		return rpc.Client{}, "", err
	}
	return rpc.Client{Socket: paths.Socket}, id, nil
}

// trainTrack is the track a train command is for: id when given, then
// $TRACKS_ID, then the track of the window holding $TMUX_PANE.
func trainTrack(command, id string) (string, error) {
	if id == "" {
		id = os.Getenv("TRACKS_ID")
	}
	if id == "" {
		paths, err := platform.Resolve()
		if err != nil {
			return "", err
		}
		if pane := ownPane(paths); pane != "" {
			id, _ = trackwin.TrackOf(tmux.New(paths.TmuxSocket), pane)
		}
	}
	if id == "" {
		return "", errNoTrack(command)
	}
	return id, nil
}

// ownPane is $TMUX_PANE when it's a pane of Tracks' tmux server, ""
// otherwise: every server numbers its panes from %0.
func ownPane(paths platform.Paths) string {
	if tmux.LocationOf(os.Getenv("TMUX"), paths.TmuxSocket) != tmux.OwnServer {
		return ""
	}
	return os.Getenv("TMUX_PANE")
}
