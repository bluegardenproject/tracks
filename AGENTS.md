# AGENTS.md

Tracks v3 runs coding agents side by side, each in a track of its own: a git worktree and a tmux
window, managed from one Tracks session. The code is in `internal/`; `main.go` hands the
command line to `internal/cli`. Open work is in [docs/ROADMAP.md](docs/ROADMAP.md).

## v4 preview
- [Core and Terminal](docs/v4/README.md) share the root Go module with v3. `apps/core/` and
  `apps/terminal/` are separate executables; `packages/protocol/` is their API contract.
- Apply the [quality contract](docs/v4/QUALITY.md) to v4 implementations regardless of model.
  Include the outcome, boundaries, required checks and escalation point in each Side Track brief.
  Report evidence for the current revision; the Main Track verifies acceptance and integration.
- `apps/internal/preview/` provides common diagnostics. Resolve preview paths through
  `apps/internal/profile/`, never v3's `internal/platform/`. Don't write to v3's state or agent files.
- `apps/core/internal/core/` serves the local API and reconciles sessions on restart.
  `apps/core/internal/store/` owns the preview's `core.db` and its separate `migrations/`.
- `apps/core/internal/supervisor/` owns one PTY, child and emulated screen outside Core's
  process. Its socket protocol is private, not the Core API.
- `apps/terminal/` is the Bubble Tea client. It uses the public local API for all session
  access and shares theme tokens and widgets with v3. Keep writes ordered; never replay
  input or launches after reconnecting. `apps/terminal_test.go` drives the built UI in a PTY.
- `make build-v4 V4_BIN_DIR="$(mktemp -d)"` builds both previews. `make test-v4` tests them;
  `make test-v3` tests v3. The map below describes v3.

## Rules
- The installed tracks may be running: never run `make install` or a bare `./tracks` while working on Tracks. Build to a temp path, and run it with its own `HOME` and `XDG_*`.
- A prompt or task never goes inline in a pane command: tmux refuses commands over about 16 KB. Write it to a file in the track's or train's folder (`agents.WritePrompt`) and have the command read it (`Line.PromptArg`).
- Tests never touch a real tmux server: use `tmuxtest.Socket(t)`. The tmux client panics in tests on any other socket.
- The database is `~/.local/state/tracks/tracks.db`. Tests use a temp file; end-to-end runs set `XDG_STATE_HOME`, and `HOME` too, since the daemon writes the reviewer subagents to `~/.claude/agents`.
- A schema change is a new file in `store/migrations/`; applied migrations are never edited.
- Colours come only from theme tokens (`theme.Token`), never colour values in code (tests may use them as data); a test enforces it. A new token goes into `theme/tokens.go` and gets a value in both built-in themes (`theme/themes/*.yaml`).
- UI uses Charm v2 (`charm.land/...`), never the v1 modules (`github.com/charmbracelet/bubbletea`, ...).
- Prompts and templates are checked against golden files in `testdata`. Changing one is a decision of its own, agreed first, never a side effect of other work.

## Map
- `cli/` commands and start-up · `platform/` paths
- `tmux/` tmux on Tracks' own socket, generated config, the prefix keys (`keys.go`) · `tmux/tmuxtest/` throwaway servers for tests
- `trackwin/` a track's window and its panes
- `theme/` design tokens, built-in themes (`themes/*.yaml`) and user theme files · `settings/` `settings.yaml` (the chosen theme, the engines) · `ui/style/` tokens to Lip Gloss colours
- `footer/` the footer's tmux status rows · `actions/` the track actions: the footer's buttons and the prompts they send · `sysinfo/` LAN, WAN, CPU and memory for the footer
- `ui/tracksview/` the Tracks window (window 0) · `ui/themecreator/` theme editor, a pane of the Settings tab
- `ui/platform/` the Platform, a track window's left pane listing its trains
- `ui/relaystation/` the Relay Station: a track's relay, read only, in a popup
- `ui/quickaccess/` the Quick Access popup (`Ctrl+b q`) · `ui/addtrack/` the New track form popup · `ui/tracksfilter/` the Tracks filter popup · `ui/confirm/` the confirm popup
- `ui/source/` the data screens read (tracks, repos, themes, engines); tracks come from the daemon
- `store/` SQLite: schema, migrations (`migrations/*.sql`, one per change), queries · `repos/` rules for adding, changing and removing repos
- `agents/` the agent CLIs (engines): finding one, its version, its MCP servers, and the pane command a track runs · `agents/claude/`, `agents/cursor/` each engine's command line, prompts and session
- `review/` what a track's reviewer is given: its brief, the diff's limit, the review marker
- `check/` what a repo's check is: its name rules, `{args}` and its quoting, the end of a run's output; `tracks/checks*.go` runs them
- `plugin/` what a plugin is: its manifest (`plugin.yaml`), the rules it follows, what the user approves · `plugins/` installing, updating and removing plugins, pinned to a commit or linked from a local folder
- `plugincheck/` checking plugin folders and reporting it as text or JSON, with exit codes 0/1/2: shared by `tracks plugin check` and `cmd/tracks-plugin-check`, which imports nothing else of Tracks (a test guards it) · `actions/plugin-check/` the GitHub Action that downloads that program from a release
- `remarks/` which top-level comments and review bodies on a PR wait for an answer, and which bots only report
- `gitgate/` read-only git for a plugin train: decides a Bash command (plain words, exact flags, `gh` reads) and sets the pane's git environment
- `hooks/` the engines' hook events and what they mean for a track's status · `notifier/` the user's notification channels
- `track/` the track domain: kinds, repos, window names · `tracks/` creating, listing, ending, resuming and cleaning tracks · `workspace/` a track's git worktrees
- `side/` side tracks: what makes a track one, when one is settled, their relay notices, the models they may run on
- `train/` the trains a track hands tasks to: handles, agents, status (the reviewer is the first; see `docs/design/trains.md`) · `relay/` the messages between a track and its trains: kinds, who may send to whom, how they're shown
- `episode/` when a track hears that a side track or a train needs someone (exits, errors, waits for an answer): once an episode, a wait only after a minute
- `decision/` the decision inbox (trains.md, Phase 3 step 3): what a track asks the user in the Relay Station, who asks, that only the UI answers, the answer as the user's relay message
- `mergeplan/` merge plans (trains.md, Phase 3 step 4): ordered PR plans, method selection, commit pinning, gate tables and the pure step machine; `tracks/mergeplans.go` stores and drives them
- `daemon/` the daemon: lock, socket, helpers, keeping the tracks in step with their windows · `rpc/` the daemon's protocol and client · `proxy/` the output ports forwarding to dev servers
- `mcp/` an MCP server on stdio, the protocol only: `tracks mcp` serves agents Tracks' tools with it (`cli/mcp.go`), each agent known by its token (`agents/token.go`)
- `ui/widget/` UI pieces more than one screen uses · `golden/` golden-file comparisons for tests
- Shared leaf packages: `git`, `notify`, `procs` (processes and the ports they listen on), `openurl` (opens an https link in the browser), `shellx`, `termtext`, `update` (`tracks update`), `watermark` (the hidden `<!-- tracks -->` marker on PR comments)
- Imports point downwards. Add packages here when they land.

## Build and test
- `make build` builds ./tracks · `go test ./...` · `go vet ./...`

## Conventions
- One package, one purpose. Files around 400 lines at most.
- Decisions are pure functions over plain data; tmux, git and processes sit at the edges.
- Test decisions and edges against real tools; skip glue. Each package has a doc comment.
