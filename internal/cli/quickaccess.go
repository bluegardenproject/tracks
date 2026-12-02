package cli

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/internal/platform"
	"github.com/bluegardenproject/tracks/internal/shellx"
	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/theme"
	"github.com/bluegardenproject/tracks/internal/tmux"
	"github.com/bluegardenproject/tracks/internal/trackwin"
	"github.com/bluegardenproject/tracks/internal/ui/confirm"
	"github.com/bluegardenproject/tracks/internal/ui/quickaccess"
	"github.com/bluegardenproject/tracks/internal/ui/style"
	"github.com/spf13/cobra"
)

// newQuickAccessCmd is what Ctrl+b q runs: Quick Access over client,
// then what was picked in it. A popup can't open another, so it opens
// them one after the other, each waiting for the last to close.
func newQuickAccessCmd() *cobra.Command {
	return &cobra.Command{
		Use:    "quick-access <client>",
		Hidden: true,
		Args:   cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			paths, err := platform.Resolve()
			if err != nil {
				return err
			}
			c := tmux.New(paths.TmuxSocket)
			if err := quickAccess(c, paths, args[0]); err != nil {
				return c.DisplayMessage("Couldn't open Quick Access: " + err.Error())
			}
			return nil
		},
	}
}

func quickAccess(c *tmux.Client, paths platform.Paths, client string) error {
	// Not over a train's overlay: what it opens acts on the tracks.
	if session, err := c.ClientSession(client); err == nil && trackwin.IsTrainSession(session) {
		return nil
	}
	picked, err := askInPopup(c, paths, client, "quick-access", quickaccess.Width, quickaccess.Height())
	if err != nil {
		return err
	}
	switch picked {
	case quickaccess.NewTrack:
		return openNewTrack(c, paths, client, "", false)
	case quickaccess.TracksFilter:
		return openTracksFilter(c, paths, client)
	case quickaccess.CloseTracks:
		return closeFromQuickAccess(c, paths, client)
	}
	return nil
}

// askInPopup runs "popup <args> <answer-file>" in a popup over client,
// at most w by h cells, and returns what it wrote to the file.
func askInPopup(c *tmux.Client, paths platform.Paths, client, args string, w, h int) (string, error) {
	command, err := selfCommand()
	if err != nil {
		return "", err
	}
	width, height, err := c.ClientSize(client)
	if err != nil {
		return "", err
	}
	t, _ := loadTheme(paths)
	answer, err := os.CreateTemp("", "tracks-popup-*")
	if err != nil {
		return "", err
	}
	answer.Close()
	defer os.Remove(answer.Name())

	popup := tmux.Popup{
		Client:     client,
		Width:      strconv.Itoa(min(width, w)),
		Height:     strconv.Itoa(min(height, h)),
		Command:    command + " popup " + args + " " + shellx.Quote(answer.Name()),
		Background: t.Value(theme.OverlayBg),
	}
	if err := c.Popup(popup); err != nil {
		return "", err
	}
	b, err := os.ReadFile(answer.Name())
	return strings.TrimSpace(string(b)), err
}

var closeQuestion = confirm.Question{
	Title:  "Close Tracks?",
	Text:   []string{"Every window closes and the agents stop.", "Tracks reopens the tracks when it starts again."},
	Action: "Close Tracks",
}

// endTrainQuestion asks to end the train handle.
func endTrainQuestion(handle string) confirm.Question {
	return confirm.Question{
		Title:  "End " + handle + "?",
		Text:   []string{"Its agent stops and its overlay closes."},
		Action: "End train",
	}
}

// confirmEndTrain asks over client, a train overlay's, whether to end
// the train handle.
func confirmEndTrain(c *tmux.Client, paths platform.Paths, client, handle string) (bool, error) {
	if client == "" {
		return false, errors.New("no client to ask on")
	}
	q := endTrainQuestion(handle)
	answer, err := askInPopup(c, paths, client, "end-train "+shellx.Quote(handle), q.Width(), q.Height())
	return answer == "yes", err
}

// closeFromQuickAccess closes Tracks once the user confirms, and says
// why over client when it can't.
func closeFromQuickAccess(c *tmux.Client, paths platform.Paths, client string) error {
	answer, err := askInPopup(c, paths, client, "close-tracks", closeQuestion.Width(), closeQuestion.Height())
	if err != nil || answer != "yes" {
		return err
	}
	if err := closeTracks(context.Background(), c, paths); err != nil {
		return c.DisplayMessage("Couldn't close Tracks: " + err.Error())
	}
	return nil
}

// askConfirm asks q in the confirm popup and writes "yes" to
// answerFile when the user confirms, "" otherwise.
func askConfirm(ctx context.Context, q confirm.Question, answerFile string) error {
	paths, err := platform.Resolve()
	if err != nil {
		return err
	}
	t, _ := loadTheme(paths)
	done, err := runPopup(ctx, confirm.New(t, q))
	if err != nil {
		return err
	}
	answer := ""
	if m, ok := done.(confirm.Model); ok && m.Confirmed() {
		answer = "yes"
	}
	return os.WriteFile(answerFile, []byte(answer), 0o600)
}

// newPopupCmd holds what runs inside the popups.
func newPopupCmd(version string) *cobra.Command {
	cmd := &cobra.Command{Use: "popup", Hidden: true}
	cmd.AddCommand(&cobra.Command{
		Use:  "quick-access <choice-file>",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, err := platform.Resolve()
			if err != nil {
				return err
			}
			t, _ := loadTheme(paths)
			done, err := runPopup(cmd.Context(), quickaccess.New(t))
			if err != nil {
				return err
			}
			var chosen string
			if m, ok := done.(quickaccess.Model); ok {
				chosen = m.Chosen()
			}
			return os.WriteFile(args[0], []byte(chosen), 0o600)
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:  "close-tracks <answer-file>",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return askConfirm(cmd.Context(), closeQuestion, args[0])
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:  "end-train <handle> <answer-file>",
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return askConfirm(cmd.Context(), endTrainQuestion(args[0]), args[1])
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:  "tracks-filter <result-file>",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return tracksFilter(cmd.Context(), version, args[0])
		},
	})
	var draft string
	var fast bool
	add := &cobra.Command{
		Use:  "add-track <client>",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return addTrack(cmd.Context(), version, args[0], draft, fast)
		},
	}
	add.Flags().StringVar(&draft, "draft", "", "fill the form with this draft")
	add.Flags().BoolVar(&fast, "fast", false, "Fast Work: a Work track on the type's agent, without the type and agent fields")
	cmd.AddCommand(add)
	return cmd
}

func runPopup(ctx context.Context, m tea.Model) (tea.Model, error) {
	done, err := tea.NewProgram(m, tea.WithContext(ctx), tea.WithColorProfile(style.Profile())).Run()
	if ctx.Err() != nil {
		return done, nil
	}
	return done, err
}

// repoNames are the Repositories tab's repos' names, and which of them
// have a prefix.
func repoNames(ctx context.Context, paths platform.Paths) ([]string, map[string]bool, error) {
	db, err := store.Open(ctx, paths.Database)
	if err != nil {
		return nil, nil, err
	}
	defer db.Close()
	all, err := db.Repos(ctx)
	names, prefixed := make([]string, len(all)), map[string]bool{}
	for i, r := range all {
		names[i] = r.Name
		prefixed[r.Name] = r.Prefix != ""
	}
	return names, prefixed, err
}
