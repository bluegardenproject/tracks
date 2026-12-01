package cli

import (
	"errors"
	"fmt"
	"os"

	"github.com/bluegardenproject/tracks/internal/mergeplan"
	"github.com/bluegardenproject/tracks/internal/review"
	"github.com/spf13/cobra"
)

func newMergeCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "merge",
		Short: "propose and manage merge plans for this track",
		Long: "Propose an ordered list of pull requests for Tracks to merge once the user approves the plan in the " +
			"Relay Station, resume a stopped plan, cancel one, or list this track's plans. Run inside a track: " +
			"the track is $TRACKS_ID.",
	}
	cmd.AddCommand(
		newMergePlanCmd(),
		newMergeResumeCmd(),
		newMergeCancelCmd(),
		newMergeListCmd(),
	)
	return cmd
}

func newMergePlanCmd() *cobra.Command {
	var prs []string
	cmd := &cobra.Command{
		Use:   "plan --pr <url> [--pr <url> ...]",
		Short: "propose a merge plan for the user to approve",
		Long: "Reads each PR's state, CI, conflicts, commit SHA and allowed merge methods from GitHub, pins each PR " +
			"to its current commit, and opens a decision in the Relay Station for the user to approve or deny. " +
			"Requires \"Let Tracks merge approved plans\" in Settings → GitHub.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if os.Getenv(review.EnvMarker) != "" {
				return fmt.Errorf("%w: only the track's agent proposes a merge plan", review.ErrAlreadyReviewing)
			}
			if len(prs) == 0 {
				return errors.New("at least one --pr <url> is required")
			}
			client, id, err := trackClient("merge plan")
			if err != nil {
				return err
			}
			plan, err := client.MergePlanPropose(c.Context(), id, prs)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(c.OutOrStdout(), mergeplan.Proposed(plan))
			return err
		},
	}
	cmd.Flags().StringArrayVar(&prs, "pr", nil, "a GitHub pull request URL, in merge order; repeatable")
	return cmd
}

func newMergeResumeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "resume <plan>",
		Short: "resume a stopped merge plan",
		Long: "Resumes a stopped merge plan after you fixed the problem on the PR it stopped at. " +
			"Each PR stays pinned to its approved commit; if new commits were pushed, Tracks pauses and asks the user again.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if os.Getenv(review.EnvMarker) != "" {
				return fmt.Errorf("%w: only the track's agent resumes a merge plan", review.ErrAlreadyReviewing)
			}
			number, err := messageNumber(args[0])
			if err != nil || number == 0 {
				return fmt.Errorf("%q isn't a merge plan's number", args[0])
			}
			client, id, err := trackClient("merge resume")
			if err != nil {
				return err
			}
			plan, err := client.MergePlanResume(c.Context(), id, number)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(c.OutOrStdout(), "Merge plan #%d resumed.\n", plan.ID)
			return err
		},
	}
}

func newMergeCancelCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "cancel <plan>",
		Short: "cancel an active merge plan",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if os.Getenv(review.EnvMarker) != "" {
				return fmt.Errorf("%w: only the track's agent cancels a merge plan", review.ErrAlreadyReviewing)
			}
			number, err := messageNumber(args[0])
			if err != nil || number == 0 {
				return fmt.Errorf("%q isn't a merge plan's number", args[0])
			}
			client, id, err := trackClient("merge cancel")
			if err != nil {
				return err
			}
			plan, err := client.MergePlanCancel(c.Context(), id, number)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(c.OutOrStdout(), "Merge plan #%d cancelled.\n", plan.ID)
			return err
		},
	}
}

func newMergeListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "list this track's merge plans",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			client, id, err := trackClient("merge list")
			if err != nil {
				return err
			}
			plans, err := client.MergePlanList(c.Context(), id)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(c.OutOrStdout(), mergeplan.FormatList(plans))
			return err
		},
	}
}
