# Tracks v4

**Design, updated 2026-12-18.** Build a headless Tracks Core and a terminal client
alongside v3 in this repository. The first proof is one interactive agent
that keeps working through a client disconnect and a Core restart, without
tmux. Workflows and remote clients build on that foundation.

| Read | For |
|---|---|
| [Vision](VISION.md) | What a person working with Tracks should experience |
| [Terminal design](UI.md) | Grand Central mockups, navigation, creating work and restoring sessions |
| [Concepts](CONCEPTS.md) | What belongs to a Station, a task, a run or a session |
| [Decisions](DECISIONS.md) | What we've agreed, the alternatives and the trade-offs |
| [Architecture](ARCHITECTURE.md) | What runs where, what survives a failure and what crosses the API |
| [Plugins v2](PLUGINS.md) | Independent integrations, workflow extensions, presets, discovery and launch inputs |
| [Preview manifest](MANIFEST.md) | Check local Plugins v2 contracts and inspect a composed workflow offline |
| [Workflow engine](WORKFLOWS.md) | Static and adaptive processes, planning, parallel assignments, feedback loops and handoff |
| [Agent orchestration](ORCHESTRATION.md) | Delegate from an interactive Track, inspect the plan and answer decisions |
| [Quality contracts](QUALITY.md) | How to brief, verify and accept v4 work now, and what Core should automate |
| [Roadmap](ROADMAP.md) | First PRs, the alpha acceptance test and the path to a release |

**Decided** is a constraint on the design. **Proposed** is a way to meet
it. **Open** needs a decision; **deferred** is outside the current scope.
Mark work **implemented** only when it ships, with a link to the change.
Record changes of direction in the decision log, including what they
supersede. A milestone here is not a list of features available today.

**Preview versus design.** The preview runs individual sessions and
[opt-in teams](ORCHESTRATION.md) in [Stations](#stations-and-settings).
Grand Central lists work, Quick
Access lists actions, and Fast Tracks is hidden. Core can
[check plugin declarations](MANIFEST.md) offline. Settings lets you
[install manifests from a directory](MANIFEST.md#local-installation)
or [Git](MANIFEST.md#git-installation-and-updates) and enable discovery in a Station.
Try [Review Pull Request](MANIFEST.md#review-a-pull-request) or
[compose a review board](MANIFEST.md#compose-a-review-board) to review two
PRs in parallel and decide on each report. Findings and decisions stay local.

## Local development install

From the checkout you want to test, with Go and Make installed:

```sh
sh apps/install.sh
tracks-v4
```

This installs only `tracks-v4` and `tracks-core-v4` in `~/.local/bin`.
Keep them together. If that directory isn't on `PATH`, run
`~/.local/bin/tracks-v4` or pass an absolute destination directory to
the script. This is a temporary source install; neither a v3 release
nor `tracks update` updates it. Your existing `tracks` stays in place.

Terminal reuses the profile's local Core or starts the sibling binary
in the background on launch. Quitting Terminal leaves Core and sessions
running. Core inherits the environment of the first launch, including
the agent search path. Start from a normal shell. The preview uses
separate Tracks state, **not** separate provider accounts or home
directories. Use the [disposable profile](#headless-core) for isolation.

To refresh after pulling changes, quit Terminal and run:

```sh
tracks-v4 stop-core
sh apps/install.sh
tracks-v4
```

`stop-core` asks this profile's Core to drain current requests and exit
without ending supervised programs. It also stops a manually started
Core for that profile. Other clients disconnect until you launch again.
Existing supervisors keep their original code until their sessions end.
To remove the preview, end its Tracks and plain sessions first, stop
Core and remove only the two preview binaries.

## Build the previews

Both entry points support help, `--version` and `paths` without starting
a session or creating a profile. Core also has a [local API](#headless-core)
and a standalone [PTY proof](#pty-proof). Both previews use `tracks-v4`
under the XDG config and state roots, separate from v3's `tracks`.
`paths` shows the local Core socket. [Try Terminal](#terminal) with the
same profile as Core.

```sh
preview=$(mktemp -d)
make build-v4 V4_BIN_DIR="$preview"
"$preview/tracks-core-v4" --version
"$preview/tracks-v4" paths
make test-v4
```

| Component | Build | Test |
|---|---|---|
| v3 | `make build` | `make test-v3` |
| [Core](../../apps/core) | `make build-core` | `make test-core` |
| [Terminal](../../apps/terminal) | `make build-terminal` | `make test-terminal` |

Preview output defaults to `dist/v4/`. `make test-v4` also exercises
both binaries together. `go test ./...` covers the whole Go module.

The v3 release workflow skips pushes confined to `apps/`, `packages/`
and `docs/v4/`. Release Please excludes those commits when it later
scans history. Changes to shared files such as `go.mod` or `Makefile`,
and commits mixing v3 and v4, still count for v3. Keep v4-only feature
commits separate. Building a preview doesn't publish a release.

## Headless Core

`tracks-core-v4 serve` runs in the foreground. It prints the Unix socket
path once it has reconciled the session registry. Use a short disposable
profile and **trusted local programs only**. Anyone with access to the
socket can start a program as you. There is no network listener.

```sh
demo=$(mktemp -d /tmp/tracks-demo.XXXXXXXX)
serve() {
  HOME="$demo" XDG_CONFIG_HOME="$demo/config" XDG_STATE_HOME="$demo/state" \
    "$preview/tracks-core-v4" serve
}
serve
```

In another terminal, set `socket` to the printed path. Each call opens a
new connection for one JSON request (up to 64 KiB) and one JSON reply.
The [contract](../../packages/protocol/sessions.go) uses API version 1.
Send `hello` to discover operations. Every request must carry the version;
an incompatible request returns `error` and Core's `version` without
dispatching the operation.

```sh
call() { printf '%s\n' "$1" | nc -U "$socket"; }
call '{"version":1,"op":"hello"}'
call '{"version":1,"op":"start","argv":["/bin/cat"],"dir":"/tmp"}'
call '{"version":1,"op":"list"}'
```

Set `id` to `session.id` from `start`. Core runs `argv` directly, in
`dir` (absolute) or Core's working directory. `attach` returns `session`
and a `terminal` snapshot with the screen fields described below. Repeat
it for a fresh view. There is no streaming or input arbitration yet.

```sh
visit() { call "{\"version\":1,\"id\":\"$id\",$1}"; }
visit '"op":"resize","cols":96,"rows":32'
visit '"op":"paste","text":"hello"'
visit '"op":"input","text":"\n"'
visit '"op":"attach"'
```

Press Ctrl+C **in Core's terminal**, then run `serve` again with the
same profile. `list` and `attach` should show the same session, size and
output. Run `visit '"op":"stop"'` to end the program, release the
supervisor and remove the record. Do this for every session before
discarding a profile, including sessions whose programs already exited.

Only one Core can serve a profile. Its private state directory holds
`core.db` (SQLite), a lock and local sockets. Core records a random ID
before launching a separate supervisor. It stores observed exit codes,
not command arguments or screens. On startup and `list`, it probes
unresolved sessions without replaying a command:

- `running`: the supervisor hasn't reported an exit.
- `exited`: `exit_code` is known. The final screen is available only
  while the supervisor survives. A known exit survives its loss.
- `interrupted`: the supervisor is missing and the outcome is unknown.
  Core won't claim it stopped a process it can't reach.
- `unavailable`: Core couldn't confirm the current status. Check `list`
  again. If a request loses its reply, don't blindly repeat it.

`GOFLAGS=-race go test -count=1 -run TestPreviewBinaries/sessions ./apps`
exercises real Core and supervisor processes across restarts, including
an exit while Core is down.

## Terminal

For an isolated test, use `preview` from [the build](#build-the-previews)
and `demo` from [the disposable profile](#headless-core). Starting Core
manually is optional. Run from the directory where you want your shell
to start:

```sh
HOME="$demo" XDG_CONFIG_HOME="$demo/config" XDG_STATE_HOME="$demo/state" \
  "$preview/tracks-v4"
```

Grand Central lists [Tracks](#interactive-tracks) by name, plain
sessions by ID and workflow runs with their status. Click
**New shell** or press `n` to start `$SHELL` (fallback `/bin/sh`). To
start a specific program instead, append `-- /bin/cat` or another
argument vector to the command above. Core runs the program with its
environment and the client's working directory.

| Action | Keyboard | Mouse |
|---|---|---|
| Start an agent in a worktree | `t` on Grand Central, or `Ctrl+B` then `t` | New Track |
| [Manage delegation](ORCHESTRATION.md) in an interactive Track | `Ctrl+B` then `p` | Platform |
| End a Track | `Ctrl+B` then `x`, choose the second option and press Enter | End Track, then confirm |
| Open a session or workflow run | ↑/↓ then Enter on Grand Central | Click its row |
| Leave a run visible in Grand Central | Esc | Back |
| Cancel a run or remove its local report | `x`, then confirm | Cancel or Remove, then confirm |
| Search actions | `Ctrl+B` then `q` | Quick Access |
| Filter by Station | `w` on Grand Central, or `Ctrl+B` then `w` | Station dropdown in Navigation |
| Configure a Station | `,` on Grand Central, or `Ctrl+B` then `,` | Settings in Navigation or Quick Access |
| Return to Grand Central | `Ctrl+B` then `d` | Home |
| Change sessions | `Ctrl+B` then ↑/↓ | Sidebar |
| Read scrollback | Shift+Page Up/Down, Esc to return | Wheel, then Live |
| Stop and remove the selected session | `Ctrl+B` then `x`, choose Stop and confirm with Enter | Stop, then confirm |
| Quit without stopping sessions | `Ctrl+B` then `q`, type `quit`, Enter, ↓, Enter | Quick Access → Quit Terminal → Quit |

In a session, `Ctrl+C` goes to the program. Press `Ctrl+B` twice to
send a literal prefix. Normal terminal paste goes through Core's paste
operation. Mouse events control Terminal, not the child; use the host
terminal's selection override for copying. In narrow views use Quick
Access for controls that don't fit. The sidebar stays visible at 60
columns and above. Drag the divider to resize it. Terminal remembers
the width but ignores saved collapse preferences for now.

Try `echo $$` in a new shell, restart **Core only** and run it again
after Terminal reconnects. The PID should match. Input is disabled while
disconnected. Check the session before retrying an interrupted action:
Terminal cannot tell if Core received it. Use **Stop** or **End Track**
to clean up each session, even after exit.

This first client polls snapshots, supports one visible PTY at a time
and sends standard xterm keys. Application-specific keyboard modes,
multi-client input ownership and split panes aren't covered yet. Adaptive
workflows, decisions, agent activity and host metrics need more than
the session API. Test the two binaries together with
`GOFLAGS=-race go test -count=1 -run TestPreviewBinaries/terminal ./apps`.

## Stations and Settings

On the first start of the new Core, existing sessions and Tracks join
**Default**. Grand Central shows all Stations. Use the Station dropdown
to filter both lists. New work belongs to the selected Station, or to
Default from Grand Central. From inside a session it belongs to that
session's Station. Returning Home clears the filter.

Open **Settings**. Click tabs or use Tab/Shift+Tab, ↑/↓ and Enter.
Esc goes back. The title names the Station you're configuring.

1. **Stations:** choose **New Station**, enter a name and save. Select a
   Station to open it or configure it. You can rename or remove named
   Stations, but must end their sessions and remove their workflow runs first.
2. **Repositories:** register an absolute path inside a trusted local Git
   checkout with a commit. Core stores the root once and assigns it to
   this Station. Select a row to assign or unassign it; a check marks
   membership. Forgetting an unassigned registration doesn't delete files.
3. **Engines:** choose a global engine and optional CLI model ID. A Station
   inherits both until you override them. Choose **Use global default**
   to resume inheritance. Blank model means no `--model` argument. The CLI
   determines which models are available. Changes apply to future Tracks.
4. **Plugins:** inspect a local directory or Git source, review the requested access
   and choose **Install without enabling**. Select the installed plugin
   to enable discovery in the Station named in the title. Git plugins
   stay pinned to the inspected commit until you apply an update.
   Choose an enabled plugin again to [approve a supported workflow](MANIFEST.md#review-a-pull-request).
   Terminal shows only the installation options supported by Core.

Core stores these preferences in the local preview database, not in the
checkout. Stations organize work; they don't isolate permissions. Terminal
hides Settings when connected to a pre-Station Core. [Refresh both
binaries](#local-development-install) to use the new operations.

The optional [Settings contract](../../packages/protocol/stations.go)
extends API v1. `list` includes `settings` and each session's `station_id`.
For example, use `call` from [Headless Core](#headless-core):

```sh
call '{"version":1,"op":"create_station","name":"Ledger"}'
# Replace STATION with the returned station_id.
call '{"version":1,"op":"register_repository","station_id":"STATION","dir":"/absolute/path/to/repo"}'
call '{"version":1,"op":"set_agent","station_id":"STATION","engine":"cursor","model":"auto"}'
call '{"version":1,"op":"list"}'
```

Omit `station_id` on `set_agent` for the global preference; pass just
the Station ID to reset an override. `rename_station` takes `station_id`
and `name`; `remove_station` takes `station_id`. `unassign_repository`
takes `station_id` and `repository` (the registered root); `forget_repository`
takes `repository` after all assignments are removed.

## Interactive Tracks

Start Core with the chosen CLI on its `PATH`. In Terminal, open **New
Track** and optionally name it. The form starts with the Station's first
assigned repository or the current directory. Click **Repo ▾** or press
`Ctrl+R` to pick another assigned repository, or type a one-off absolute
Git path. Use Tab to move, arrows to switch between Claude Code (`claude`)
and Cursor (`agent`, with `cursor-agent` as fallback), and Enter to
create. Switching engines drops the other engine's model. Type the first
prompt directly into the agent.

Core uses the local `HEAD` commit, not uncommitted changes. It creates
`tracks-preview/<track ID>` and a linked worktree under the preview
state directory. No fetch or push. Core disables Git hooks for its own
Git operations. A worktree shares the repository's Git objects, refs and
configuration: **not a sandbox**. Use a throwaway clone for experiments.
Agents inherit Core's environment minus `TRACKS_*`, `GIT_*` and some
parent terminal markers. Core adds Station discovery and the
[team CLI environment](ORCHESTRATION.md). Use a separate home and XDG roots as above;
the preview does not install hooks, generate agent files, bypass trust
dialogs or change provider permissions.

The API adds two capabilities. Both are optional for plain sessions.

```sh
call '{"version":1,"op":"create_track","dir":"/absolute/path/to/repo","engine":"claude","name":"Release notes"}'
# Set id to session.id, not session.track.id.
visit '"op":"end_track"'
```

`start` and `create_track` accept `station_id` (default `default`).
`create_track` can use an assigned `repository` instead of `dir`; omit
`engine` and `model` for Station defaults. `list` and `attach` include
`session.track` with the Track ID, name, engine, optional model, source
repo, base commit, branch and worktree path. Quit Terminal
or restart Core and open the named row to resume the **live process**.
Status is process state, not agent progress. There is no provider-level
resume after exit, prompt replay, hook integration, or support for zero
or multiple repositories yet. If startup was interrupted, check `list`
and inspect the recorded directory before retrying. An unreachable
supervisor without a confirmed exit requires manual investigation.

**End Track** checks the worktree before stopping the agent and again
before non-forced removal. Save changes and move untracked or ignored
files out first. Restore the Track branch if you switched away. A failed
check leaves the worktree available; retry after resolving it. Don't
edit the worktree concurrently with removal. A branch with new commits
is kept locally (`kept_branch`); an unchanged, unused branch is removed.
The session-only `stop` operation refuses Tracks.

`GOFLAGS=-race go test -count=1 -run TestPreviewBinaries/interactive ./apps`
drives Terminal and Core with real Git and deterministic CLI stand-ins.
It checks output while disconnected, one process and one request across
Core restart, safe cleanup, failed launch and preservation of local edits.
Manual macOS startup checks reached Claude Code 2.1.347's theme chooser
and Cursor Agent 2026.12.14-b001b4d's login prompt in isolated profiles.
Authenticated conversations and provider-specific approval flows remain
unverified.

## PTY proof

`tracks-core-v4 supervise -- program [args...]` runs the
[supervisor](../../apps/core/internal/supervisor) as its own foreground
process. It starts **one** program in a fresh PTY, prints the path of a
private Unix socket and keeps the screen and exit status until interrupted.
The supervisor uses `creack/pty` for the controlling terminal and Charm's
`cvt` for emulation. Both build without CGO on macOS and Linux.

To try it with the build above, use a disposable directory and a simple
interactive program:

```sh
HOME="$preview" XDG_CONFIG_HOME="$preview/config" XDG_STATE_HOME="$preview/state" \
  "$preview/tracks-core-v4" supervise -- /bin/cat
```

In another terminal set `socket` to the printed path. Each command below
opens a new connection, exchanges one JSON request and response, then
disconnects. `nc` needs Unix socket support.

```sh
printf '%s\n' '{"op":"resize","cols":96,"rows":32}' | nc -U "$socket"
printf '%s\n' '{"op":"paste","text":"hello"}' | nc -U "$socket"
printf '%s\n' '{"op":"input","text":"\n"}' | nc -U "$socket"
printf '%s\n' '{"op":"snapshot"}' | nc -U "$socket"
```

The PTY starts at 80×24. Input is queued, not proof that the child has
processed it. A snapshot returns the rendered screen, zero-based cursor,
alternate-screen and visibility flags, dimensions, up to 256 lines of
main-screen scrollback and `exit_code` once known (`-1` for a signal).
Send `{"op":"input","text":"\u0004"}` to end `cat` on an empty line.
Take another snapshot, then press Ctrl+C in the supervisor terminal to
remove the socket. If the child is still running, cancellation stops its
process group. This isn't containment: descendants that start a new group
or outlive the leader may survive. After the child exits, the supervisor
allows up to one second to drain trailing output from the PTY.

This is a local experiment for trusted programs running as you. It has
no remote listener, agent integration or session registry. The socket
is **not** the Core API. It serves one request at a time, up to 64 KiB.
A PTY write that exceeds its one-second deadline fails the session.
Use `go test -race -count=1 ./apps/core/internal/supervisor` to exercise
the terminal without a provider account. The socket test disconnects,
triggers a screen change through a separate pipe, waits for the child
to confirm a cursor reply, then reconnects and checks the same PID.

## Starting from v3

The [current roadmap](../ROADMAP.md) remains separate. In particular:

- [Trains](../design/trains.md) and the [software factory](../design/factory.md)
  describe delegation, questions, decisions, CI and handoff. Side Tracks
  can already discover and start plugin Trains on their own relay.
- The [agent protocol](../design/protocol.md) describes plugin manifests,
  live agents and message envelopes. The v4 workflow design must account
  for these contracts; it doesn't assume every proposal there shipped.
- [Backends and repo config](../design/backends.md) covers services and
  configuration trust. The [review](../design/review.md) and
  [sandbox](../design/sandbox.md) notes capture constraints to check
  before porting those features.
