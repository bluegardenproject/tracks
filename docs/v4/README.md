# Tracks v4

**Design, 2026-12-14.** Build a headless Tracks Core and a terminal client
alongside v3 in this repository. The first proof is one interactive agent
that keeps working through a client disconnect and a Core restart, without
tmux. Workflows and remote clients build on that foundation.

| Read | For |
|---|---|
| [Vision](VISION.md) | What a person working with Tracks should experience |
| [Concepts](CONCEPTS.md) | What belongs to a Station, a task, a run or a session |
| [Decisions](DECISIONS.md) | What we've agreed, the alternatives and the trade-offs |
| [Architecture](ARCHITECTURE.md) | What runs where, what survives a failure and what crosses the API |
| [Quality contracts](QUALITY.md) | How to brief, verify and accept v4 work now, and what Core should automate |
| [Roadmap](ROADMAP.md) | First PRs, the alpha acceptance test and the path to a release |

**Decided** is a constraint on the design. **Proposed** is a way to meet
it. **Open** needs a decision; **deferred** is outside the current scope.
Mark work **implemented** only when it ships, with a link to the change.
Record changes of direction in the decision log, including what they
supersede. A milestone here is not a list of features available today.

## Build the previews

Both entry points support help, `--version` and `paths` without starting
a process or creating a profile. Core also has a [PTY proof](#pty-proof).
Both previews use
`tracks-v4` under the XDG config and state roots, separate from v3's
`tracks`. `paths` shows the local Core socket they will share.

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
