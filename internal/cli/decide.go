package cli

import (
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/bluegardenproject/tracks/internal/decision"
	"github.com/bluegardenproject/tracks/internal/review"
	"github.com/spf13/cobra"
)

func newDecideCmd() *cobra.Command {
	var question, bodyFile string
	var options, refs []string
	var withdraw string
	cmd := &cobra.Command{
		Use:   "decide --question <text> [--option <label>]... [--ref <pr-path-or-url>]... [--body-file -]",
		Short: "ask the user to decide something, in the Relay Station",
		Long: "Opens a decision in the track's Relay Station: the question, a body (--body-file, - for stdin) such " +
			"as proposed wording, refs (a PR's URL, #123, a file's path in the repo, or an https URL) and up to " +
			strconv.Itoa(decision.MaxOptions) + " options, such as Approve and Deny; the user can always reply in " +
			"words too. It returns at once with the decision's number; the user's answer comes as a relay message " +
			"from @user, which wakes you. --withdraw <number> takes a decision back, as when the user answered it " +
			"in the chat. A main track or a plain Work track asks; a side track asks its main track on the relay. " +
			"Run inside a track: the track is $TRACKS_ID.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if os.Getenv(review.EnvMarker) != "" {
				return fmt.Errorf("%w: only the track's agent asks the user", review.ErrAlreadyReviewing)
			}
			client, id, err := trackClient("decide")
			if err != nil {
				return err
			}
			if c.Flags().Changed("withdraw") {
				if question != "" || len(options) > 0 || len(refs) > 0 || bodyFile != "" {
					return errors.New("--withdraw takes a decision's number alone")
				}
				number, err := messageNumber(withdraw)
				if err != nil || number == 0 {
					return fmt.Errorf("%q isn't a decision's number", withdraw)
				}
				if err := client.DecideWithdraw(c.Context(), id, number); err != nil {
					return err
				}
				_, err = fmt.Fprintf(c.OutOrStdout(), "Decision #%d is withdrawn.\n", number)
				return err
			}
			if question == "" {
				return errors.New("--question is required: what the user decides")
			}
			body := ""
			switch bodyFile {
			case "":
			case "-":
				if body, err = readMessage(c.InOrStdin()); err != nil {
					return err
				}
			default:
				f, err := os.Open(bodyFile)
				if err != nil {
					return err
				}
				body, err = readMessage(f)
				f.Close()
				if err != nil {
					return err
				}
			}
			d, err := client.Decide(c.Context(), id, decision.Request{Question: question, Body: body, Options: options, Refs: refs})
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(c.OutOrStdout(), decision.Opened(d))
			return err
		},
	}
	cmd.Flags().StringVar(&question, "question", "", "what the user decides, one line")
	cmd.Flags().StringArrayVar(&options, "option", nil, "an option's label, such as Approve; repeatable")
	cmd.Flags().StringArrayVar(&refs, "ref", nil, "a PR's URL, #123, a file's path in the repo, or an https URL; repeatable")
	cmd.Flags().StringVar(&bodyFile, "body-file", "", "a file with the body, such as proposed wording; - for stdin")
	cmd.Flags().StringVar(&withdraw, "withdraw", "", "take back the decision with this number, such as 3 or #3")
	return cmd
}
