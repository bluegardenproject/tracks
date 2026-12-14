# Tracks roadmap

What's open after v2.0.0. Add freely; delete an item once it ships. v1's
design notes (`docs/design/`) and the v2 plans (`docs/v2/`) were deleted with
the v2.0.0 release; git history keeps them.

The [Tracks v4 design and roadmap](v4/README.md) cover the headless Core
and terminal client to be built alongside v3. The work below is for the
current application.

## Next

- **Backends and repo config** ([docs/design/backends.md](design/backends.md)):
  a checked-in `.tracks/config.yaml`, named ports, proxy groups, Scala, Python
  and TypeScript services next to frontends. Steps 0–9, one PR each.
- **Reviews** ([docs/design/review.md](design/review.md)): steps 1–9 and 12
  are built. A new review starts a fresh reviewer; questions go to the
  existing one (`tracks review --ask`). Open: the verify pass (step 10) and
  calibration (step 11), which wait for testing and discussion.
- **Trains** ([docs/design/trains.md](design/trains.md)): v1, the side
  tracks (Phase 2) and Phase 3 are built: the Platform, the Relay Station,
  GitHub's events on the relay, side tracks stacked and grouped under their
  main track (folded in Station), the decision inbox, checks Tracks runs,
  merge plans, models for side tracks, and attached PRs (`tracks pr attach`,
  `tracks side new --pr`). What continues is in the Agent protocol below.
  Maybe: the notifications endpoint to poll GitHub early, if a minute
  proves slow.
- **Agent protocol (v2)** ([docs/design/protocol.md](design/protocol.md)):
  plugins as packages of `train` and `track` components, in a
  `tracks-plugins` repo; Tracks' MCP server first. Built: the MCP server
  (relay, proxy, panes, checks, merge plans, PRs), the envelope's `outcome`
  and `refs`, the plugin store and manifest, the Plugins tab, settings with
  descriptions, `tracks plugin check` and the manifest's JSON Schema, and
  plugin trains: `train_start`, read-only, `requires_mcp`, read-only git and
  a pull request to review (protocol 1.5), Claude only.
  The order is in protocol.md, "Order".
  - **In progress:** plugin train follow-ups (a `message` relay kind wakes
    an idle plugin train); passing an agent's first prompt through a file
    instead of the command line; installing a plugin from a subfolder of a
    repo; CI runs no longer cancelled by PR edits.
  - **Next:** programmable messages (step 7: deferred delivery and leases
    first, then the user's gates), design first; plugin track types (the
    second half of step 4); the MCP gateway, context providers and event
    handlers (step 5); the first plugins (step 6): an investigator exists
    in `tracks-plugins`; a research agent and a watcher are left.
- **Software factory** ([docs/design/factory.md](design/factory.md)): the
  user hands a task to a main track, which runs it through side tracks
  and trains to ready PRs and comes back only with questions or "done".
  Planning: trains' states as events, checks passing as an event, tasks,
  the main track's checklist, fewer permission prompts.
- **Cursor with a model that's gone:** Cursor refuses an unknown `--model`
  and exits, where Claude Code falls back to the organisation's default and
  warns. Tracks no longer checks models itself, so a track on a gone Cursor
  model ends as an agent error. Open: start the agent again without
  `--model` once it exits that way, and tell the track.
- **Worktree setup:** submodules (step 4 of Backends).
- **Homebrew:** a formula built from the release binaries and checked against
  `SHA256SUMS`, updated by each release, depending on tmux. A brew-installed
  Tracks leaves updates to `brew upgrade`: `tracks update` and the update check
  say so instead of replacing the binary. Open: an own tap or homebrew-core.
- **Confirm Cursor's markers on a real screen:** the plan-approval and
  mode-switch markers Tracks reads from the Cursor agent CLI.
- **GitHub Copilot as an engine:** the Engines tab finds and adds the
  `copilot` CLI, but tracks don't run on it yet. Next: its session
  (`--session-id`), start command (`-i`, `--model`, permissions), status
  hooks, prompts, reviewer and trust question. It also reads hooks from
  `.claude/settings.json`, so Claude's mustn't fire for it.

## Follow-ups

- **Migrations by name** (to discuss: is it common enough to fix?): the
  store counts applied migrations (`user_version`), so files are applied
  by position. Side tracks adding migrations in parallel can break it:
  merged out of order, a database skips one and runs another twice
  (2026-11-27: 0029 merged before 0027 and 0028, caught before a
  release). An option: record applied migrations by name in a table,
  carrying over today's databases by their count; `0025` already exists
  twice. The cheaper alternative: number migrations when they merge.
- **`tracks relay show` needs a message number**, and there's no way to
  list the messages already read, so an old one is hard to find again.
- **A plugin extending another** (reuse a public plugin's brief with a
  private addition), only if copying hurts.
- **A train's report with a small chart**, later.
- **Sandboxing plugins' code and command-running trains** (discussion):
  dropped for v2's plugins; see protocol.md, "Not in scope, yet", with
  [Sandcat](https://sandcat.virtuslab.com/latest/index.html) as an option.
- **Sandboxing a whole track** and **per-stack sandbox allowances** (Go caches
  and hosts the agent's sandbox blocks): findings, risks and a spike plan in
  [docs/design/sandbox.md](design/sandbox.md).
- **Install and update progress**: `scripts/install.sh` and `tracks update` show nothing
  for the few seconds they take (a progress bar for the download, a byte counter in
  `tracks update`).
- **Internal logs**, for crashes: a log per process (`slog`) with a panic recover and
  rotation, `tracks logs --bundle` with secrets redacted, and a "Download logs" button in
  Settings → About.
- Renaming a repo that tracks use.
- The model a track actually ran, including what Cursor's "auto" picked.
- The folder trust prompt for Ask and Plan tracks without repos.
- Cursor `create-chat` hangs with an unused `XDG_CONFIG_HOME`.
- Agents asking questions in plain text instead of their question tool.
- `NOCASE` folds only A–Z.
- **Security, from the 2026-11 hardening (#263):** a sandboxed agent can
  still write the shared primary `.git/config`, so filter drivers (via a
  worktree's `.gitattributes`) run in Tracks' safe `git status`, and the
  daemon's fetches honour `core.sshCommand` and `remote.*.uploadpack`.
  The lasting fix: narrow the agent's sandbox to the primary repo's
  `objects/`, `refs/`, `logs/` and its own `worktrees/<name>`.
- **2026-11 codebase audit follow-ups**
  ([docs/design/audit-follow-ups.md](design/audit-follow-ups.md)): the remaining
  security, prompt/permission, concurrency/reliability, and architecture items
  after #263, #266 and #275.
- Proxy and dev servers ([docs/design/proxy.md](design/proxy.md)):
  - A track window closed outside Tracks leaves its dev servers only tmux's
    SIGHUP; nothing cleans up servers orphaned by a crash.
  - Adding a repo with a setup or dev servers to a running track doesn't
    tell its agent, whose prompt has no Setup or Dev servers paragraph.
  - A server whose setup failed shows as crashed in `tracks servers` and the
    Proxy tab.
  - The Proxy tab doesn't dim a guessed server type yet.
  - `ui/tracksview/model.go` and `details.go` are over 400 lines.

## Features

- **Subscriptions** (to discuss): a task subscribed to a repo, which Tracks
  runs on an event — for example every new PR gets a review that reports its
  findings as comments on the PR, or dependency update PRs are checked and
  merged (trickier, since merging needs extra care and approval gates). Built
  first: the **watermark** (`<!-- tracks -->`, #317) on every PR comment
  Tracks posts, so Tracks and the user can tell its comments from personal
  ones.
- **Fast Tracks** (the Settings section is a placeholder): templates that preset
  repos, kind, engine and setup commands, stored in the database. Station's
  Fast Track frame has the first one built in, Fast Review: a pull request
  link pasted there opens a Review track on it. How to start the others is
  open.
- **Quick switcher** popup (`Ctrl+b s`), and more Quick Access entries.
- **Each repo's own MCP servers** (`.mcp.json`, `.cursor/mcp.json`) on the
  Engines tab.
- **Prompts:** viewing and editing the prompts each engine gets, with v1's text
  as the default.
  To discuss: customising Tracks' system prompt, such as instructions per
  repo or for the user. They would carry rules that belong to one repo,
  for example how migrations are numbered or in which order PRs merge,
  which Tracks doesn't handle itself (see trains.md, Phase 3 step 4).
- **Notifications:** clicking one switches to its track; platforms other than
  macOS.
- **Status:** a "your turn" status; the running tool and the last message as a
  snippet; CI checks and review state on PRs; hooks talking back (review gates);
  a screen-polling fallback for CLIs without hooks.
- **Supervision:** restarting a failing agent automatically, with a limit;
  telling a crash from a failed start.
- **Resuming an archived track,** behind a setting.
- **An event timeline** per track.
- **History:** search, filters and paging.
- **Track actions** (the PR comment buttons, moving to the sidebar's
  Signals with [trains](design/trains.md)): more buttons beside "open
  comments", such as failing CI; the prompts they send editable in Settings,
  (whether review fixes are amended or added as new commits now follows the
  repo's merge methods, see [trains](design/trains.md), "Branch updates"); a key to run them without the mouse. Now and then an
  uplifting message in the row instead of the track's info, behind a setting.
