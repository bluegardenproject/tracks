package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/decision"
	"github.com/bluegardenproject/tracks/internal/mcp"
	"github.com/bluegardenproject/tracks/internal/mergeplan"
	"github.com/bluegardenproject/tracks/internal/platform"
	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/review"
	"github.com/bluegardenproject/tracks/internal/rpc"
	"github.com/bluegardenproject/tracks/internal/tmux"
	"github.com/bluegardenproject/tracks/internal/tracks"
	"github.com/spf13/cobra"
)

func newMCPCmd(version string) *cobra.Command {
	return &cobra.Command{
		Use:   "mcp",
		Short: "serve Tracks' tools to the agent of a track over MCP, on stdio",
		Long: "An MCP server on stdio, which the agent's engine starts: the relay, the dev servers, the checks and the panes " +
			"of the agent's track, as tools. The agent is known by $" + agents.TokenEnv + ", which Tracks gives " +
			"each agent it starts; without it, no tools.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			socket, err := mcpSocket(os.Getenv("TRACKS_SOCKET_DIR"))
			if err != nil {
				return err
			}
			env := mcpEnv{Token: os.Getenv(agents.TokenEnv), Track: os.Getenv("TRACKS_ID"),
				Reviewer: os.Getenv(review.EnvMarker) != "", Train: os.Getenv("TRACKS_TRAIN")}
			paths, err := platform.Resolve()
			if err != nil {
				return err
			}
			server := mcp.Server{Name: "tracks", Version: version, Tools: mcpTools(env, socket, paths.TmuxSocket)}
			return server.Serve(c.Context(), c.InOrStdin(), c.OutOrStdout())
		},
	}
}

// mcpSocket is the daemon's socket: in dir, the pane's
// TRACKS_SOCKET_DIR, or where Tracks keeps it.
func mcpSocket(dir string) (string, error) {
	if dir != "" {
		return platform.Socket(dir), nil
	}
	paths, err := platform.Resolve()
	return paths.Socket, err
}

// mcpEnv is what tracks mcp knows of its agent: its token, its track
// as the pane says, whether it's a reviewer, and its train handle when
// running inside a plugin train.
type mcpEnv struct {
	Token, Track, Train string
	Reviewer            bool
}

// trainTitleHelp describes train_start's title to the agent.
const trainTitleHelp = `a short name for what this train is for, with the ticket key when there is one, such as "daily errors" or "LIVE-12345 bug report"; give one each time`

// trainPRHelp describes train_start's pr to the agent.
const trainPRHelp = `a GitHub pull request link, such as https://github.com/owner/repo/pull/123: a checkout of its head, with its base branch fetched, whoever's the pull request is, is what the train's git and reads point at, and the train runs in an empty folder, not in the checkout or this track's repo. Its repo must be on the Repositories tab. Without it the train works in this track's first repo`

// mcpTools are the tools for env's agent, which reach the daemon on
// socket and the track's window on tmuxSocket: none without a token,
// nor for a reviewer, which has no relay of its own to write to. A
// plugin train gets only the relay tools.
func mcpTools(env mcpEnv, socket, tmuxSocket string) []mcp.Tool {
	if env.Token == "" || env.Reviewer {
		return nil
	}
	// The daemon answers for the token's track, whatever id a call names.
	client := rpc.Client{Socket: socket, Token: env.Token}
	id := env.Track
	noArgs := map[string]any{"type": "object", "properties": map[string]any{}}
	messages := func(msgs []relay.Message, err error) (string, error) {
		if err != nil {
			return "", err
		}
		return relay.FormatAll(msgs), nil
	}
	relaySend := mcp.Tool{
		Name: "relay_send",
		Description: "Send a train or side track a message: to takes its handle, or a prefix only one of them " +
			"has, such as reviewer. In a side track or train, to track sends to its track, and another side track's " +
			"handle asks it a question or answers one, at most " + strconv.Itoa(relay.PairLimit) +
			" messages between the two. kind is question, answer, report, event or message; message is the track's follow-up to a train or side track. outcome gives the message a " +
			"short status: pass, blocked, done or needs-input. refs say what it's about: a PR's URL, #123 for a " +
			"PR of the track's repo, a file's path in the repo, or an https URL; at most " + strconv.Itoa(relay.MaxRefs) + ". " +
			"reply_to names the question or report an answer answers, by its number: one asked or sent to this " +
			"track, to whoever asked or sent it. A question stays open until an answer names it.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"to":      map[string]any{"type": "string", "description": "a handle, or a prefix only one has; track for a train's or side track's track"},
				"kind":    map[string]any{"type": "string", "enum": []string{"question", "answer", "report", "event", "message"}},
				"body":    map[string]any{"type": "string", "description": "the message"},
				"message": map[string]any{"type": "string", "description": "the same as body; body wins when both are given"},
				"outcome": map[string]any{"type": "string", "enum": relay.Outcomes,
					"description": "pass, blocked, done or needs-input"},
				"refs": map[string]any{"type": "array", "items": map[string]any{"type": "string"},
					"maxItems": relay.MaxRefs, "description": "a PR's URL, #123, a file's path in the repo, or an https URL"},
				"reply_to": map[string]any{"type": "integer", "minimum": 1,
					"description": "the number of the question or report an answer answers"},
			},
			"required": []string{"to", "kind"},
		},
		Call: func(ctx context.Context, args json.RawMessage) (string, error) {
			var a struct {
				To, Kind, Body, Message string
				Outcome                 relay.Outcome
				Refs                    []string
				ReplyTo                 *int64 `json:"reply_to"`
			}
			if err := json.Unmarshal(args, &a); err != nil {
				return "", err
			}
			body := cmp.Or(a.Body, a.Message)
			var reply int64
			if a.ReplyTo != nil {
				if reply = *a.ReplyTo; reply <= 0 {
					return "", fmt.Errorf("%d isn't a message's number", reply)
				}
			}
			m, err := client.RelaySend(ctx, id, a.To, relay.Kind(a.Kind), body,
				relay.Fields{Outcome: a.Outcome, Refs: a.Refs, ReplyTo: reply})
			if err != nil {
				return "", err
			}
			return sent(m), nil
		},
	}
	relayRead := mcp.Tool{
		Name:        "relay_read",
		Description: "The messages not yet read on the relay, now marked read.",
		Schema:      noArgs,
		Call: func(ctx context.Context, _ json.RawMessage) (string, error) {
			return messages(client.RelayRead(ctx, id))
		},
	}
	relayWait := mcp.Tool{
		Name:        "relay_wait",
		Description: "Wait for messages on the relay, then return them as relay_read does.",
		Schema:      noArgs,
		Call: func(ctx context.Context, _ json.RawMessage) (string, error) {
			return messages(client.RelayWait(ctx, id))
		},
	}
	relayWho := mcp.Tool{
		Name:        "relay_who",
		Description: "Who's on this track's relay: the track, its trains and its side tracks.",
		Schema:      noArgs,
		Call: func(ctx context.Context, _ json.RawMessage) (string, error) {
			members, err := client.RelayWho(ctx, id)
			if err != nil {
				return "", err
			}
			var out strings.Builder
			err = printMembers(&out, members)
			return out.String(), err
		},
	}
	if env.Train != "" {
		return []mcp.Tool{relaySend, relayRead, relayWait, relayWho}
	}
	return []mcp.Tool{
		relaySend,
		{
			Name: "train_kinds",
			Description: "The plugin trains this track can start with train_start, read now: each one's <plugin>/<train> " +
				"name, its plugin and the MCP servers it covers. A train works through those servers and reports back, which " +
				"keeps their raw data out of your context. The reviewer isn't listed: tracks review starts it.",
			Schema: noArgs,
			Call: func(ctx context.Context, _ json.RawMessage) (string, error) {
				kinds, err := client.TrainKinds(ctx, id)
				if err != nil {
					return "", err
				}
				return formatTrainKinds(kinds), nil
			},
		},
		{
			Name: "train_start",
			Description: "Start a plugin train on this track, in a hidden tmux session of its own. kind names an " +
				"enabled plugin's train as <plugin>/<train>: train_kinds lists them. task is what the train should " +
				"do; its report arrives on the relay. Only a track's agent may start trains. Give each train a title.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"kind":  map[string]any{"type": "string", "description": "plugin train kind as <plugin>/<train>, from train_kinds"},
					"task":  map[string]any{"type": "string", "description": "the task for the train"},
					"title": map[string]any{"type": "string", "description": trainTitleHelp},
					"pr":    map[string]any{"type": "string", "description": trainPRHelp},
				},
				"required": []string{"kind", "task"},
			},
			Call: func(ctx context.Context, args json.RawMessage) (string, error) {
				var a struct {
					Kind, Task, Title, PR string
				}
				if err := json.Unmarshal(args, &a); err != nil {
					return "", err
				}
				started, err := client.TrainStart(ctx, id, a.Kind, a.Task, a.Title, a.PR)
				if err != nil {
					return "", err
				}
				return fmt.Sprintf("Started @%s (%s on %s). Its report will arrive on the relay.", started.Handle, started.Kind, started.Engine), nil
			},
		},
		{
			Name: "ask_user",
			Description: "Ask the user to decide something, in the track's Relay Station, with a notification: a " +
				"question, a body (such as proposed wording), refs and up to " + strconv.Itoa(decision.MaxOptions) +
				" options, such as Approve and Deny; the user can always reply in words too. It returns at once " +
				"with the decision's number; the user's answer comes as a relay message from @user, which wakes " +
				"you. tracks decide --withdraw <number> takes one back. A main track or a plain Work track asks.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"question": map[string]any{"type": "string", "description": "what the user decides, one line"},
					"body":     map[string]any{"type": "string", "description": "what the user needs to decide, such as proposed wording"},
					"options": map[string]any{"type": "array", "items": map[string]any{"type": "string"},
						"maxItems": decision.MaxOptions, "description": "the options' labels, such as Approve and Deny"},
					"refs": map[string]any{"type": "array", "items": map[string]any{"type": "string"},
						"maxItems": relay.MaxRefs, "description": "a PR's URL, #123, a file's path in the repo, or an https URL"},
				},
				"required": []string{"question"},
			},
			Call: func(ctx context.Context, args json.RawMessage) (string, error) {
				var r decision.Request
				if err := json.Unmarshal(args, &r); err != nil {
					return "", err
				}
				d, err := client.Decide(ctx, id, r)
				if err != nil {
					return "", err
				}
				return decision.Opened(d), nil
			},
		},
		{
			Name: "merge_plan",
			Description: "Propose a merge plan: an ordered list of GitHub PR URLs for Tracks to merge once the user " +
				"approves it in the Relay Station. Tracks reads each PR's CI, conflicts, commit SHA and the repo's " +
				"allowed merge methods, pins each PR to its approved commit, and opens a decision for the user. " +
				"A main track or plain Work track proposes; requires \"Let Tracks merge approved plans\" in Settings → GitHub.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"prs": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string"},
						"minItems":    1,
						"description": "GitHub pull request URLs in merge order",
					},
				},
				"required": []string{"prs"},
			},
			Call: func(ctx context.Context, args json.RawMessage) (string, error) {
				var a struct {
					PRs []string `json:"prs"`
				}
				if err := json.Unmarshal(args, &a); err != nil {
					return "", err
				}
				plan, err := client.MergePlanPropose(ctx, id, a.PRs)
				if err != nil {
					return "", err
				}
				return mergeplan.Proposed(plan), nil
			},
		},
		relayRead,
		relayWait,
		relayWho,
		{
			Name:        "proxy_status",
			Description: "This track's dev servers, with their state and address, and what else listens in its panes.",
			Schema:      noArgs,
			Call: func(ctx context.Context, _ json.RawMessage) (string, error) {
				servers, err := client.Servers(ctx, id)
				if err != nil {
					return "", err
				}
				var out strings.Builder
				err = listServers(&out, servers)
				return out.String(), err
			},
		},
		{
			Name: "check_run",
			Description: "Run one of the checks the user declared for this track's repos, such as its tests or its " +
				"linter, in a pane of the track outside your sandbox, and wait for it: at most " +
				fmtDuration(tracks.CheckTimeout) + ". name picks the check; without one, every check runs in turn. " +
				"args go to a check whose command takes them, each quoted; repo narrows to one repo's checks. " +
				"It returns how it went, the last lines of " +
				"its output and the path of the whole log. If the call is stopped before the result comes, call it " +
				"again with the same name, args and repo: it waits for the run under way instead of starting another. " +
				"check_list lists the checks.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name": map[string]any{"type": "string", "description": "the check, as check_list names it; none for all"},
					"args": map[string]any{"type": "array", "items": map[string]any{"type": "string"},
						"description": "arguments, for a check that takes them, such as a test file"},
					"repo": map[string]any{"type": "string", "description": "only this repo's checks, when the track has several"},
				},
			},
			Call: func(ctx context.Context, args json.RawMessage) (string, error) {
				var a struct {
					Name, Repo string
					Args       []string
				}
				if err := json.Unmarshal(args, &a); err != nil {
					return "", err
				}
				results, err := client.Check(ctx, rpc.CheckParams{ID: id, Name: a.Name, Repo: a.Repo, Args: a.Args})
				if err != nil {
					return "", err
				}
				return formatChecks(results), nil
			},
		},
		{
			Name:        "check_list",
			Description: "The checks of this track's repos: each one's name, repo and command, and whether it takes arguments.",
			Schema:      noArgs,
			Call: func(ctx context.Context, _ json.RawMessage) (string, error) {
				checks, err := client.Checks(ctx, id)
				if err != nil {
					return "", err
				}
				var out strings.Builder
				err = listChecks(&out, checks)
				return out.String(), err
			},
		},
		{
			Name: "pr_comment",
			Description: "Post a top-level comment on a GitHub pull request, ending with the hidden Tracks " +
				"watermark so Tracks and the user can tell it from a personal comment. Always use this tool " +
				"(or tracks pr comment) instead of gh pr comment.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"url":  map[string]any{"type": "string", "description": "the pull request URL (https://github.com/owner/repo/pull/N)"},
					"body": map[string]any{"type": "string", "description": "the comment body"},
				},
				"required": []string{"url", "body"},
			},
			Call: func(ctx context.Context, args json.RawMessage) (string, error) {
				var a struct {
					URL, Body string
				}
				if err := json.Unmarshal(args, &a); err != nil {
					return "", err
				}
				url, err := client.PRComment(ctx, a.URL, a.Body)
				if err != nil {
					return "", err
				}
				if url == "" {
					return "Posted.", nil
				}
				return url, nil
			},
		},
		{
			Name: "pr_reply",
			Description: "Post a reply on a GitHub pull request review thread, ending with the hidden Tracks " +
				"watermark, and optionally resolve the thread (for bot threads). Always use this tool " +
				"(or tracks pr reply) instead of calling addPullRequestReviewThreadReply directly.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"thread_id": map[string]any{"type": "string", "description": "the review thread's GraphQL node ID"},
					"body":      map[string]any{"type": "string", "description": "the reply body"},
					"resolve":   map[string]any{"type": "boolean", "description": "resolve the thread after replying"},
				},
				"required": []string{"thread_id", "body"},
			},
			Call: func(ctx context.Context, args json.RawMessage) (string, error) {
				var a struct {
					ThreadID string `json:"thread_id"`
					Body     string `json:"body"`
					Resolve  bool   `json:"resolve"`
				}
				if err := json.Unmarshal(args, &a); err != nil {
					return "", err
				}
				url, err := client.PRReply(ctx, a.ThreadID, a.Body, a.Resolve)
				if err != nil {
					return "", err
				}
				if url == "" {
					return "Posted.", nil
				}
				return url, nil
			},
		},
		{
			Name: "pr_attach",
			Description: "Attach a GitHub pull request this track didn't open for read-only monitoring. Its @github " +
				"events (CI failures, conflicts, review threads, merged, closed) arrive on this track's relay " +
				"without running automatic actions.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"url": map[string]any{"type": "string", "description": "the pull request URL (https://github.com/owner/repo/pull/N)"},
				},
				"required": []string{"url"},
			},
			Call: func(ctx context.Context, args json.RawMessage) (string, error) {
				var a struct {
					URL string `json:"url"`
				}
				if err := json.Unmarshal(args, &a); err != nil {
					return "", err
				}
				return client.PRAttach(ctx, id, a.URL)
			},
		},
		{
			Name: "pr_detach",
			Description: "Detach an attached (watched) GitHub pull request from this track. A track's own PR " +
				"cannot be detached.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"url": map[string]any{"type": "string", "description": "the pull request URL (https://github.com/owner/repo/pull/N)"},
				},
				"required": []string{"url"},
			},
			Call: func(ctx context.Context, args json.RawMessage) (string, error) {
				var a struct {
					URL string `json:"url"`
				}
				if err := json.Unmarshal(args, &a); err != nil {
					return "", err
				}
				return client.PRDetach(ctx, id, a.URL)
			},
		},
		{
			Name: "panes_list",
			Description: "The panes beside this track's agent: terminals, dev servers, setup, checks, each with the number " +
				"tracks close takes, what runs in it and the ports it listens on.",
			Schema: noArgs,
			Call: func(ctx context.Context, _ json.RawMessage) (string, error) {
				track, err := client.Agent(ctx)
				if err != nil {
					return "", err
				}
				t := tmux.New(tmuxSocket)
				w, err := trackWindow(t, sessionName, track)
				if err != nil {
					return "", fmt.Errorf("list the panes: %w", err)
				}
				var out strings.Builder
				err = listPanes(ctx, &out, t, w)
				return out.String(), err
			},
		},
	}
}
