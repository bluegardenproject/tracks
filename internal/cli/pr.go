package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"unicode/utf8"

	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/review"
	"github.com/bluegardenproject/tracks/internal/rpc"
	"github.com/bluegardenproject/tracks/internal/tracks"
	"github.com/spf13/cobra"
)

func newPRCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "pr",
		Short: "comment on, reply to, or attach GitHub pull requests",
		Long: "Posts watermarked comments and review-thread replies on GitHub pull requests through Tracks, " +
			"and attaches or detaches pull requests for read-only monitoring on this track's relay.",
		PersistentPreRunE: func(*cobra.Command, []string) error {
			if os.Getenv(review.EnvMarker) != "" {
				return fmt.Errorf("%w: reviewers don't post to or attach GitHub PRs", review.ErrAlreadyReviewing)
			}
			return nil
		},
	}
	cmd.AddCommand(newPRCommentCmd(), newPRReplyCmd(), newPRAttachCmd(), newPRDetachCmd())
	return cmd
}

func newPRCommentCmd() *cobra.Command {
	var body string
	cmd := &cobra.Command{
		Use:   "comment <url> [--body <text>]",
		Short: "post a watermarked top-level comment on a pull request",
		Long:  "Posts a top-level comment on the GitHub pull request at <url>, reading the body from stdin when --body isn't given.",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			text, err := prBody(c, body)
			if err != nil {
				return err
			}
			client, err := prClient()
			if err != nil {
				return err
			}
			url, err := client.PRComment(c.Context(), args[0], text)
			if err != nil {
				return err
			}
			return printPosted(c.OutOrStdout(), url)
		},
	}
	cmd.Flags().StringVar(&body, "body", "", "the comment text (reads stdin when omitted)")
	return cmd
}

func newPRReplyCmd() *cobra.Command {
	var body string
	var resolve bool
	cmd := &cobra.Command{
		Use:   "reply <thread-id> [--body <text>] [--resolve]",
		Short: "post a watermarked reply on a pull request review thread",
		Long:  "Posts a reply to the GitHub pull request review thread <thread-id>, reading the body from stdin when --body isn't given, and resolves the thread with --resolve.",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			text, err := prBody(c, body)
			if err != nil {
				return err
			}
			client, err := prClient()
			if err != nil {
				return err
			}
			url, err := client.PRReply(c.Context(), args[0], text, resolve)
			if err != nil {
				return err
			}
			return printPosted(c.OutOrStdout(), url)
		},
	}
	cmd.Flags().StringVar(&body, "body", "", "the reply text (reads stdin when omitted)")
	cmd.Flags().BoolVar(&resolve, "resolve", false, "resolve the review thread after replying")
	return cmd
}

func newPRAttachCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "attach <url>",
		Short: "watch a pull request this track didn't open",
		Long: "Attaches the GitHub pull request at <url> to this track for read-only monitoring. Its @github " +
			"events (CI failures, conflicts, review threads, merged, closed) arrive on this track's relay " +
			"without running automatic policies. Run inside a track: the track is $TRACKS_ID.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			client, id, err := prTrackClient("pr attach")
			if err != nil {
				return err
			}
			msg, err := client.PRAttach(c.Context(), id, args[0])
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(c.OutOrStdout(), msg)
			return err
		},
	}
}

func newPRDetachCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "detach <url>",
		Short: "stop watching an attached pull request",
		Long:  "Detaches a pull request previously attached to this track. A track's own PR cannot be detached.",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			client, id, err := prTrackClient("pr detach")
			if err != nil {
				return err
			}
			msg, err := client.PRDetach(c.Context(), id, args[0])
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(c.OutOrStdout(), msg)
			return err
		},
	}
}

func prTrackClient(command string) (rpc.Client, string, error) {
	id := os.Getenv("TRACKS_ID")
	token := os.Getenv(agents.TokenEnv)
	if id == "" && token == "" {
		return rpc.Client{}, "", errNoTrack(command)
	}
	client, err := prClient()
	return client, id, err
}

func prClient() (rpc.Client, error) {
	socket, err := mcpSocket(os.Getenv("TRACKS_SOCKET_DIR"))
	if err != nil {
		return rpc.Client{}, err
	}
	return rpc.Client{Socket: socket, Token: os.Getenv(agents.TokenEnv)}, nil
}

func prBody(c *cobra.Command, flagBody string) (string, error) {
	if c.Flags().Changed("body") {
		if !utf8.ValidString(flagBody) {
			return "", errors.New("the text isn't UTF-8")
		}
		return flagBody, nil
	}
	b, err := io.ReadAll(io.LimitReader(c.InOrStdin(), tracks.MaxPRCommentBody+1))
	switch {
	case err != nil:
		return "", err
	case len(b) > tracks.MaxPRCommentBody:
		return "", fmt.Errorf("the text is longer than the %d bytes GitHub allows", tracks.MaxPRCommentBody)
	case !utf8.Valid(b):
		return "", errors.New("the text isn't UTF-8")
	}
	return string(b), nil
}

func printPosted(w io.Writer, url string) error {
	if url == "" {
		_, err := fmt.Fprintln(w, "Posted.")
		return err
	}
	_, err := fmt.Fprintln(w, url)
	return err
}
