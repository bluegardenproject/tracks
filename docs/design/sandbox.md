# Sandboxing

Two separate problems, both called "sandbox". Status: discussion, nothing built (2026-12-08).

## 1. Commands the agent's own sandbox blocks

Inside Claude Code's sandbox, a plain `go build` or `go test` fails: it can't write
`~/Library/Caches/go-build` or `~/go/pkg/mod`, and can't reach `proxy.golang.org` or
`sum.golang.org`. Tests that use tmux sockets or `/tmp` fail too. Every stack has the same
need (Node: npm's cache and registry).

What works today, by hand: `GOCACHE=$TMPDIR/gocache GOMODCACHE=$HOME/go/pkg/mod GOPROXY=off`
(a read-only module cache, no network). It only builds what the module cache already holds.

**Idea: per-repo or per-stack sandbox allowances.** Tracks already writes sandbox settings
for each agent (`hooks/install.go` adds the daemon socket). A stack preset (Go, Node, ...)
would add its cache paths and registry hosts there, so the workaround goes away for every
track. This is close to what Sandcat calls presets.

## 2. Running a whole track in a sandbox

Goal: the main track creates one sandbox that it, its side tracks and its trains all run in.
The win is security: a malicious PR, comment or dependency can't leak credentials or call
hosts that weren't allowed.

### Sandcat

[Sandcat](https://sandcat.virtuslab.com/latest/index.html) (from its docs; maturity, licence
and macOS support not confirmed):

- Docker plus a dev container, for running agents without permission prompts.
- Three containers: mitmproxy as WireGuard server, a client with `NET_ADMIN` and an iptables
  kill switch, and the agent container sharing the client's network namespace.
- Ordered allow/deny network rules, default deny, presets (go, node, github, anthropic, ...).
  DNS is filtered by the same rules.
- Secrets: the agent holds `SANDCAT_PLACEHOLDER_<NAME>`; the proxy swaps in the real value
  only for the listed hosts, and answers 403 anywhere else.
- Supports Claude Code, Cursor CLI, Codex and Copilot CLI.
- CLI: `sandcat init --agent ... --ide ... --stacks ...`, `sandcat run [cmd]`, `attach`,
  `compose`, `destroy`. Needs Docker with `docker compose`, and `yq`.
- Git over SSH is unsupported; remotes are rewritten to HTTPS.
- Subscription logins (Claude's browser login, say) bypass the placeholder swap.

### What it would buy

Not just limits on what the agent does: its credentials stay out of its reach, and calls to
hosts that weren't allowed fail. That is the real answer to prompt injection from a PR or
comment.

### Expected difficulties (a reading of the code, unverified)

- **Where things run.** Tracks, tmux, the daemon and checks stay on the host; only the agent
  process moves in. A pane runs `sandcat run claude ...` instead of `claude ...`.
- **Hooks and MCP.** They call the `tracks` binary and the daemon's Unix socket. The
  container needs a Linux `tracks` build, and the socket must cross the boundary. A bind-mounted
  socket may not work on Docker Desktop for Mac.
- **Worktrees.** A worktree's `.git` points into the primary repo's `.git/worktrees/<name>`,
  so the primary `.git` must be mounted. Narrow it to `objects/`, `refs/`, `logs/` and the
  track's own `worktrees/<name>`: the same fix as the ROADMAP's security item.
- **One sandbox for many tracks.** Sandcat is per project, one compose stack per workspace.
  A main track with side tracks and trains means several worktrees in one container group:
  bend Sandcat, or build the grouping ourselves.
- **Git over SSH.** `git` and `gh` run outside the agent's sandbox for this reason. Moving
  them in means a token routed through the proxy.
- **Engine logins.** Subscription tokens sit in the agent's home; only API-key setups get the
  full secret protection.
- **Docker** becomes a hard dependency, with macOS file-share slowness on big worktrees.

### Plan

1. Ship the per-stack allowances (problem 1) as a small change.
2. Run a spike of 1-2 days: one track's Claude in a Sandcat container from a Tracks pane.
   Pass/fail questions:
   - Do hooks and the MCP server work through the socket?
   - Does the worktree's `.git` work with a narrowed mount?
   - Does a push over HTTPS work through the proxy?
   - Does `tracks relay` work from inside?
3. Decide on a full integration after the spike. A real feature is weeks: settings per repo
   and stack, the Linux build in the image, a shared sandbox for side tracks and trains, checks,
   auth for each engine, and a fallback without Docker.

### Open questions

- The main threat to stop: a malicious PR or comment, a leaked credential, or a runaway agent?
- Is Docker acceptable on users' machines, or is something lighter wanted?
- Read the Sandcat repository first: licence, macOS, Podman, its per-agent pages.
