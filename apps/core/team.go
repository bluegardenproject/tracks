package main

import (
	"context"
	"fmt"

	"github.com/bluegardenproject/tracks/packages/protocol"
	"github.com/spf13/cobra"
)

// teamOp is one team command. Its API operation is "team_"+name. A command
// that takes input lists the JSON fields it accepts; one without never reads
// stdin. team_enable and team_answer belong to the user and have no command.
type teamOp struct {
	name, short, long, example string
	fields                     []string
}

var teamOps = []teamOp{
	{
		name:  "get",
		short: "Print the team snapshot (any member); null when teams are not enabled",
		long: `Print the team: its plan version, limits, assignments with their state,
revision and evidence, the plan history and the relay messages you may see.
Prints null, with exit status 0, when the team is not enabled.`,
		example: `  "$TRACKS_CORE" team get
  "$TRACKS_CORE" team get | jq '.assignments[] | {id, state, revision}'
  "$TRACKS_CORE" team get --fingerprint    # also prints the fingerprint on stderr, for team wait --since`,
	},
	{
		name:  "plan",
		short: "Add briefs to the plan, or replace queued ones (Main)",
		long: `Plan work. "briefs" are added incrementally; a brief whose id is still
queued replaces it. Plan, accept and release automatically start ready work
within the team's limits. Use dispatch to resume after a restart.

Fields: version (the plan version you last read), reason, briefs.
A brief: id (kebab-case), role ("side" or "train"), objective, criteria
(the acceptance criteria, see docs/v4/QUALITY.md) and needs (IDs of briefs
that must be accepted first, may be empty).`,
		example: `  "$TRACKS_CORE" team plan <<'JSON'
  {"version":0,"reason":"split the work","briefs":[
    {"id":"api","role":"side","objective":"Add the endpoint","criteria":"go test ./... passes","needs":[]}]}
  JSON`,
		fields: []string{"version", "reason", "briefs"},
	},
	{
		name:  "send",
		short: "Send a message, question or answer on the relay (any member)",
		long: `Send to "main" or to a running assignment ID.

Fields: to, kind ("message", "question" or "answer"), text, reply_to
(the question number, required for answers only) and options.
Main alone asks the user: to "user", kind "decision", with 2 to 6 options.
The user's answer arrives as a relay message.`,
		example: `  echo '{"to":"main","kind":"question","text":"Rebase or merge?"}' | "$TRACKS_CORE" team send
  echo '{"to":"api","kind":"answer","text":"Merge.","reply_to":4}' | "$TRACKS_CORE" team send
  echo '{"to":"user","kind":"decision","text":"Ship now?","options":["yes","no"]}' | "$TRACKS_CORE" team send`,
		fields: []string{"to", "kind", "text", "reply_to", "options"},
	},
	{
		name:  "report",
		short: "Report your result to Main (the assignment's owner)",
		long: `Report that your assignment is ready for acceptance. Core records the
revision you stand on. Put what Main needs to verify in the text: the
revision, each gate's result, commands, links and limitations.

Fields: text.`,
		example: `  echo '{"text":"Revision abc123: go test -race ./apps/core passes; PR https://..."}' | "$TRACKS_CORE" team report`,
		fields:  []string{"text"},
	},
	{
		name:  "accept",
		short: "Accept an assignment at the revision you checked (Main)",
		long: `Accept a reported assignment. Name the revision you verified; Core
checks it against the revision the owner reported.

Fields: assignment, revision.`,
		example: `  echo '{"assignment":"api","revision":"abc123"}' | "$TRACKS_CORE" team accept`,
		fields:  []string{"assignment", "revision"},
	},
	{
		name:  "cancel",
		short: "Cancel an assignment (Main); never stops its child",
		long: `Cancel an assignment. Its child keeps running until you stop it.
Release it afterwards.

Fields: assignment.`,
		example: `  echo '{"assignment":"api"}' | "$TRACKS_CORE" team cancel`,
		fields:  []string{"assignment"},
	},
	{
		name:  "release",
		short: "End the child of a clean accepted, cancelled or failed assignment (Main)",
		long: `End the child of an assignment that is accepted, cancelled or failed.
Core refuses while its worktree holds unsaved work.

Fields: assignment.`,
		example: `  echo '{"assignment":"api"}' | "$TRACKS_CORE" team release`,
		fields:  []string{"assignment"},
	},
	{
		name:  "dispatch",
		short: "Resume queued work, for example after Core restarted (Main)",
		long: `Launch queued assignments whose needs are accepted. Core never launches
or replays input by itself after a restart. Takes no input.`,
		example: `  "$TRACKS_CORE" team dispatch`,
	},
}

const teamLong = `Work as a Main Track, Side Track or Train through Core's team API.

Output: every command prints the team as one line of JSON on stdout.
Errors go to stderr with exit status 1.

Identity comes from the environment Tracks gives team members, never from
flags or input: TRACKS_TEAM_MAIN is the Main Track's ID and TRACKS_TEAM_KEY
is your private key (never printed). TRACKS_ASSIGNMENT names a Side Track
or Train's assignment. Core decides what your role may do.
If TRACKS_CORE is set it is this program's absolute path.

Input: commands with fields read one JSON object from stdin (at most 64 KiB,
unknown fields refused; "key" is refused). get and dispatch ignore stdin.

Writes are never retried. If one fails with "outcome unknown", run team get
before sending it again.

Waiting: team wait blocks until the snapshot changes (assignment state,
revision, evidence or messages) and prints it. See team wait --help.`

func newTeamCommand(ctx context.Context) *cobra.Command {
	team := &cobra.Command{
		Use:   "team",
		Short: "Coordinate a Main Track with its Side Tracks and Trains (JSON in, JSON out)",
		Long:  teamLong,
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, args []string) error { return cmd.Help() },
	}
	for _, op := range teamOps {
		team.AddCommand(newTeamOpCommand(ctx, op))
	}
	team.AddCommand(newTeamWaitCommand(ctx))
	return team
}

func newTeamOpCommand(ctx context.Context, op teamOp) *cobra.Command {
	var fingerprint bool
	cmd := &cobra.Command{
		Use:     op.name,
		Short:   op.short,
		Long:    op.long,
		Example: op.example,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := teamClientFromEnv()
			if err != nil {
				return err
			}
			var input protocol.TeamCommand
			if op.fields != nil {
				if input, err = readTeamCommand(ctx, cmd.InOrStdin(), op); err != nil {
					return fmt.Errorf("team %s: %w", op.name, err)
				}
			}
			team, err := client.call(ctx, "team_"+op.name, input)
			if err != nil {
				return err
			}
			return client.print(cmd, team, fingerprint)
		},
	}
	if op.name == "get" {
		cmd.Flags().BoolVar(&fingerprint, "fingerprint", false, "also print the snapshot's fingerprint on stderr")
	}
	return cmd
}

func (t teamClient) print(cmd *cobra.Command, team *protocol.Team, withFingerprint bool) error {
	out, fp, err := t.render(team)
	if err != nil {
		return err
	}
	if _, err := cmd.OutOrStdout().Write(out); err != nil {
		return err
	}
	if withFingerprint {
		fmt.Fprintf(cmd.ErrOrStderr(), "fingerprint %s\n", fp)
	}
	return nil
}
