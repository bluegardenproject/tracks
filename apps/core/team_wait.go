package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"time"

	"github.com/bluegardenproject/tracks/packages/protocol"
	"github.com/spf13/cobra"
)

const (
	defaultWait = 30 * time.Second
	maxWait     = 2 * time.Minute
)

var (
	waitPoll           = time.Second
	teamExit           = os.Exit
	fingerprintPattern = regexp.MustCompile(`^[0-9a-f]{24}$`)
)

const waitLong = `Block until the team snapshot changes, then print it like team get.

"Changed" means any difference in the snapshot: an assignment's state,
revision, evidence or problem, a new message, a plan change. Without --since
the baseline is the snapshot read when the command starts. To miss nothing
between two waits, pass the fingerprint the previous call printed on stderr
(or team get --fingerprint printed) as --since.

Each wait is bounded (default 30s, at most 2m) and only reads. Exit status:
  0  the snapshot changed; it is on stdout
  2  no change before the timeout; nothing on stdout; wait again
  1  error`

func newTeamWaitCommand(ctx context.Context) *cobra.Command {
	var since string
	var timeout time.Duration
	cmd := &cobra.Command{
		Use:   "wait [--since FINGERPRINT] [--timeout 30s]",
		Short: "Wait for the team snapshot to change, with a bounded timeout",
		Long:  waitLong,
		Example: `  "$TRACKS_CORE" team wait
  "$TRACKS_CORE" team get --fingerprint   # prints "fingerprint 3f9c..." on stderr
  "$TRACKS_CORE" team wait --since 3f9c0a1b2c3d4e5f6a7b8c9d --timeout 60s`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if since != "" && !fingerprintPattern.MatchString(since) {
				return errors.New("--since takes the fingerprint printed by team get --fingerprint or team wait")
			}
			if timeout < time.Second || timeout > maxWait {
				return fmt.Errorf("--timeout must be between 1s and %s", maxWait)
			}
			client, err := teamClientFromEnv()
			if err != nil {
				return err
			}
			changed, err := client.wait(ctx, cmd, since, timeout)
			if err != nil {
				return err
			}
			if !changed {
				teamExit(2)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&since, "since", "", "wait for a snapshot that differs from this fingerprint")
	cmd.Flags().DurationVar(&timeout, "timeout", defaultWait, "give up after this long (1s to 2m)")
	return cmd
}

// wait polls team_get, the only call it makes, until the fingerprint differs
// from the baseline. Core's own answers end the wait with an error; a
// connection that fails is tried again until the deadline.
func (t teamClient) wait(ctx context.Context, cmd *cobra.Command, since string, timeout time.Duration) (changed bool, err error) {
	parent := ctx
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	deadline, _ := ctx.Deadline()
	baseline, current := since, ""
	var failure error
	for {
		team, err := t.call(ctx, "team_get", protocol.TeamCommand{})
		var transport *transportError
		switch {
		case err == nil:
			out, fp, err := t.render(team)
			if err != nil {
				return false, err
			}
			current, failure = fp, nil
			if baseline == "" {
				baseline = fp
			}
			if fp != baseline {
				if _, err := cmd.OutOrStdout().Write(out); err != nil {
					return false, err
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "changed; fingerprint %s\n", fp)
				return true, nil
			}
		case ctx.Err() != nil || !time.Now().Before(deadline):
		case errors.As(err, &transport):
			failure = err
		default:
			return false, err
		}
		// Don't start another dial at the deadline: its socket timeout
		// can arrive before the context timer reports cancellation.
		var next <-chan time.Time
		if time.Until(deadline) > waitPoll {
			next = time.After(waitPoll)
		}
		select {
		case <-ctx.Done():
			switch {
			case parent.Err() != nil:
				return false, errors.New("interrupted")
			case failure != nil:
				return false, failure
			case current == "":
				return false, fmt.Errorf("Core did not answer within %s", timeout)
			}
			fmt.Fprintf(cmd.ErrOrStderr(), "no change within %s; fingerprint %s\n", timeout, current)
			return false, nil
		case <-next:
		}
	}
}
