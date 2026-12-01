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
		Short: "post watermarked comments and replies on GitHub pull requests",
		Long: "Posts comments and review-thread replies on GitHub pull requests through Tracks, ending each with " +
			"the hidden Tracks watermark so Tracks and the user can tell them from personal ones.",
		PersistentPreRunE: func(*cobra.Command, []string) error {
			if os.Getenv(review.EnvMarker) != "" {
				return fmt.Errorf("%w: reviewers don't post to GitHub", review.ErrAlreadyReviewing)
			}
			return nil
		},
	}
	cmd.AddCommand(newPRCommentCmd(), newPRReplyCmd())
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
