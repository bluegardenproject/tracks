# tracks

Run coding agents ([Claude Code](https://docs.claude.com/en/docs/claude-code)
and the [Cursor CLI](https://cursor.com/cli)) in parallel, each in its own git
worktree, from one tmux session. Your editor's checkout never moves while an
agent works.

## Install

```bash
curl -fsSL https://raw.githubusercontent.com/bluegardenproject/tracks/main/scripts/install.sh | bash
```

Downloads the binary for your system from the latest release into `~/.tracks`
and adds it to your `PATH`, after checking it against the `SHA256SUMS`
published with the release. If it can't verify the download, it installs
nothing and exits non-zero. Uninstall with
[`scripts/uninstall.sh`](scripts/uninstall.sh).

`tracks update` installs a newer release over the running binary
(`tracks update --check` only reports). The daemon restarts on the next
`tracks`, and tracks still running are interrupted; Resume brings them back.

Requires `git`, tmux 3.4 or newer, and the `claude` or Cursor `agent` CLI on
your `PATH`. Linux and macOS only.

### From source

```bash
make build                            # ./tracks, with Go 1.25
scripts/install.sh --local ./tracks   # into ~/.tracks, with the PATH setup
```

`make install` copies the build to `~/.tracks` directly.

## Use

```bash
tracks
```

Opens Tracks on its own tmux server, with the Tracks window first. Start it
from a plain terminal: inside another tmux it refuses rather than nesting.
Your `~/.tmux.conf` isn't used; personal tmux overrides go in
`~/.config/tracks/tmux.conf`.

The **Tracks window** has four tabs:

- **Station:** your tracks with their status and PRs. Select one for its
  details and actions: Resume, Archive, Derail, Promote.
- **Repositories:** the repos tracks can work in, each with its base branch.
- **Engines:** the agent CLIs Tracks found, their versions and models.
- **Settings:** theme and theme creator, defaults per track type, archiving,
  notifications, keys.

Every track has a window of its own: the agent on the left, terminals on the
right. The footer on every window lists the tracks; click one, or use the keys
below. Above the list, the track you're in gets its buttons: for each of its
PRs with comments waiting on the agent (review threads, and comments and review
bodies from others it hasn't answered), "PR #23 · solve 4 comments" sends the
agent to fix and answer them. By default Tracks sends it on its own when new
ones come in, and a side track reports the outcome to its main track; what to
do about them is a setting under Settings → GitHub, which can also have the
agent ask you before it replies to a person. Bots that only report (CI,
scanners, coverage) are left out; name more as `ignore_commenters` under
`github:` in `settings.yaml`. Without a button, the row quietly shows the track's name,
status, and agent and model.

| Keys | |
|---|---|
| `Ctrl+b q` | Quick Access: New track, Tracks filter, Close Tracks |
| `Ctrl+b n` / `p` | next / previous track |
| `Ctrl+b <` / `>` | first / last track |
| `Ctrl+b 1`…`9` | track by number |
| `Ctrl+b t` | add a terminal to the track |

### Track types

- **Work:** a fresh worktree per repo, on a branch of its own.
- **Ask** and **Plan:** read-only in your checkout. Promote one to make it a
  Work track with its own worktrees.
- **Review:** checks a PR or branch out and reviews it.
- **Doc review:** reviews a file on disk (a spec, a one-pager, a deck as PDF),
  optionally with an opinion and a check of its claims against your repos.

Review and Doc review take a **candor** level from 1 (radical candor) to 10
(honest, gently framed), which changes only how findings are worded.

### Inside a track

The agent can run these, and so can you in a track's terminal:

- `tracks review` reviews the branch with a separate agent session.
- `tracks new <type>` opens a new track, with the prompt the agent wrote for it.
- `tracks terminal` opens a terminal pane beside the agent.
- `tracks panes` lists the panes beside the agent; `tracks close <pane>` ends what runs in one and closes it.
- `tracks add-repo <repo>` adds a worktree of another repo to the track.
- `tracks promote` turns an Ask or Plan track into a Work track.

Agents announce a pull request with a line `TRACKS_PR_URL=<url>`; Station
follows each PR until it's merged or closed.

### Plugins

`tracks plugin add <git url>` installs a plugin: trains and track types from a
repository, pinned to a commit, after you approve what it asks for. To check
one you're writing, `tracks plugin check <folder>...` runs the rules install
follows; `--json` prints the results as JSON. Its exit code is 0 when every
folder passes, 1 when one has problems, 2 on a usage error.

A plugin can set a `display_name` (up to 32 characters, protocol 1.3), and the
track that starts one of its trains gives it a short `title`, such as
`ABC-123 bug report`. The Platform, the Relay Station and `tracks relay who`
show the train as `[Acme Logs] ABC-123 bug report`; its handle, which
messages and `tracks train end` use, is made from the title
(`abc-123-bug-report`), not random digits.

A plugin's train can read the plugin's own folder, so it can ship files for its
brief to point to, such as `reference/` or `scripts/`, which the train reads
only when it needs them. It can read there, not write.

A train's `requires_mcp` names the MCP servers it needs from you, by the name
`claude mcp list` prints, such as `datadog` or a claude.ai connector like
`Mixpanel EU MCP (For Agent Intent & Platform)`. The `claude.ai ` prefix is
optional, case and repeated spaces don't matter, and two connectors of one
product (Mixpanel US and EU) are told apart by their full names. The train gets
only the servers it names. To limit it to some of a server's tools, write
`- server: Mixpanel` and `tools: [Run-Query, Get-Events]` (protocol 1.4); you
approve the list, and the train's other calls to that server are refused,
though the model still sees those tools.

A read-only train can also read git (`git: read`, protocol 1.5): it gets a shell
that accepts only plain read commands (`git log`, `diff`, `show`, `blame`,
`grep`, …) and refuses everything else, with a reason. `git: pr` adds GitHub's
pull request reads (`gh pr view`, `gh pr diff`, `gh pr checks`, `gh api` GET)
through your `gh` login; the approval says so. Start such a train on a pull
request with `tracks train start --pr <url>` (or `train_start`'s `pr`): git and
the train's reads are pointed at a detached worktree of the pull request's head,
with the base fetched, which is removed when the train ends; the train itself
runs in an empty folder of its own, so nothing the pull request holds loads as
settings, and the track's repo, with its `.env` files, isn't in reach. The repo must be on the Repositories tab. `gh` must be logged in
through its own config (not `GH_TOKEN`). Claude only, and git 2.40 or newer.

A plugin repo's CI can run just the checker. Each release carries
`tracks-plugin-check-<os>-<arch>`, a small program with the same arguments and
output, and the repo has a GitHub Action around it: it downloads the checker
from the release you name, verifies it against that release's `SHA256SUMS`, and
checks every folder with a `plugin.yaml` (or the one in `path`). A plugin
without a `README.md` fails.

```yaml
name: Plugin check
on: [push, pull_request]
permissions:
  contents: read
jobs:
  check:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
      - uses: bluegardenproject/tracks/actions/plugin-check@v3.20.0
        with:
          version: v3.20.0
```

Name a release that includes the action, and the same tag twice: the action
doesn't pick `version` from its own ref. Linux and macOS runners are supported.

### Closing and coming back

Close Tracks from Quick Access, or with `tracks stop`. The tracks stay: the
next `tracks` reopens the ones that were open, each agent continuing its
conversation where it stopped. A track that couldn't be reopened comes back
with Resume in Station.

## Glossary

| Word | Meaning |
|---|---|
| track | one agent working on one task, in its own worktrees and window |
| Station | the tab listing your tracks |
| engine | an agent CLI a track runs on: Claude Code or Cursor |
| Quick Access | the popup on `Ctrl+b q` |
| Resume | start a track's agent again, continuing its conversation |
| Promote | give an Ask or Plan track its own worktrees, as a Work track |
| Archive | put a finished track away: its worktrees and local branches go, what was pushed stays, and the record moves to the archive |
| Derail | delete a track for good: worktrees, branches and record |

## Files

`tracks paths` prints them. By default:

- `~/.config/tracks`: `settings.yaml`, your themes, `tmux.conf` overrides
- `~/.local/state/tracks`: the tracks database, the daemon's socket and log,
  the worktrees
