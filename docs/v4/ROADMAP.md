# Tracks v4 roadmap

**Proposed order.** Build and test one usable path at a time. Keep v3
available throughout. The first milestone proves the execution model;
the second proves delegation and handoff. Neither requires a graphical
client or a public server.

## First milestone: v4.0.0-alpha.1

Use the [manual quality contract](QUALITY.md) for each implementation.
The PTY reconnect case is the first opportunity to test the handoff
between an implementer and an independent verifier.

### First changes

1. **Monorepo and isolation.** Add independent Core and Terminal build and
   test targets alongside v3. Start with one Go module, `apps/core`,
   `apps/terminal` and a shared protocol package. Keep the current root
   build intact. Exercise both generations in CI on Linux and macOS.
   Separate v4 changes from v3 release automation at this step.
2. **Execution proof.** Start a real interactive program under a separate
   supervisor without tmux. Attach, detach, resize, recover screen state
   and observe exit. Choose PTY and terminal libraries on that evidence.
3. **Headless Core.** Expose a minimal local API to start, list, attach to
   and stop sessions. Reconcile with the supervisor after Core restarts.
   Test an exit during downtime and an incompatible client.
4. **Terminal.** Connect through the API. Render an interactive session,
   reconnect and navigate using the existing theme, frames and keyboard
   conventions. Check narrow screens, input, focus and scrollback.
5. **Interactive Track.** Create a disposable Git worktree and run one
   supported agent end to end. Validate the other engine separately;
   document any gaps in permissions, hooks, status and resume support.

### Acceptance test

On a host also running v3, with separate test repositories and profiles:

- [ ] Start v4 Core without a UI or tmux. Connect Terminal and create a
      Track with a worktree. Start Claude Code or Cursor CLI in it.
- [ ] Detach Terminal during work. Reconnect to the same live session,
      see output produced while away and continue the conversation.
- [ ] Restart Core while the agent runs. Reattach without launching a
      second agent, replaying its prompt or losing the worktree.
- [ ] End the test Track explicitly. Verify that v4 cleaned up its own
      processes and left v3's sessions, data and installation untouched.
- [ ] Repeat the lifecycle in automated tests with a deterministic
      interactive program, without a provider account or real user state.

### Side-by-side rules

Give previews distinct executable names, config and state roots, databases,
sockets, locks, logs, plugin folders, worktree paths and branch namespaces.
Isolate generated agent files, hooks, MCP registrations and the executables
resolved by child processes. A separate binary name alone isn't isolation.
Use temporary homes and XDG roots in tests. Don't auto-import or migrate
v3 data. Check both the [path resolver](../../internal/platform/paths.go)
and the [daemon's helper installation](../../internal/daemon/handlers.go)
for paths that might collide.

## Next milestone: one feature through to QA

Run the [reference workflow](VISION.md) on Tracks itself. Keep a plain
interactive Track working alongside it throughout.

**Design together before building:** test the Station, [Plugins v2](PLUGINS.md)
and [workflow engine](WORKFLOWS.md) against a Ledger feature, an investigation
without code changes and a Tracks feature using the same GitHub integration.
Settle what a step promises and how contributions fit together before
freezing a manifest format. These examples don't require access to company
systems to test the platform.

1. **Stations and navigation.** Open work in a default or named Station.
   Find active work in Grand Central, participants in context and actions
   in Quick Access. Hide Fast Tracks; don't duplicate running work in the
   action menu. Keep New Track independent of a workflow.
2. **Collaboration.** Give an assignment an owner, dependencies and
   visible evidence. Resolve a specialist question without the user.
   Recover an unanswered decision after restart. Keep run state separate
   from Station Memory and published documentation.
3. **Workflow runtime.** Exercise a static review/fix loop and reuse it
   across parallel assignments in an adaptive plan. Replan one dependency
   without restarting independent work. Return a failed gate to its owner,
   reject stale evidence and preserve the contract on reassignment. Bound
   retries and verify the combined result before one QA handoff, without
   merging.
4. **Plugins.** Run the same process from a plugin definition. Use one
   integration independently and as a dependency. Enable an extra check
   through the step view without forking the base. Verify that an existing
   run keeps its versions, a missing specialist is visible and a plugin
   can't drop a Station requirement. Check all three PR modes.
5. **Inspect and improve.** From the [step view](UI.md#workflow-steps),
   inspect configuration, live work and past attempts. Measure waiting
   time, interventions and review iterations by workflow version. Compare
   total cost and time per accepted result alongside downstream defects.

## Releases and migration

**Decided:** Core must be installable without Terminal. Someone installing
Tracks locally should get a tested pair.

**Proposed:** tag them together during the alpha. Publish separate assets
and checksums. Test a client against supported older Core versions before
adopting independent release schedules. A product release can then name
a tested combination. Don't version internal packages just because they
live in a monorepo.

Before publishing a preview:

- Check the [Release Please configuration](../../release-please-config.json)
  and [release workflow](../../.github/workflows/release-please.yml).
  They currently describe one root release. Keep v4 changes out of v3's
  release calculation and preserve the existing plugin checker assets.
- Both the [installer](../../scripts/install.sh) and the
  [updater](../../internal/update/update.go) use GitHub's `releases/latest`.
  Verify that preview and component releases cannot become its target.
  Never offer an unrelated binary as a v3 update.

Before stable, compare the interactive path against v3, test both engines,
measure concurrent sessions and recovery under load, and provide an
explicit import and rollback path for supported settings, repositories,
themes and plugins. List any unsupported data before import.

**Open:** branch strategy, preview channels, the compatibility window,
release manifests and the v3 maintenance period.

**Deferred:** remote transports, a web client, Electron, mobile, multiple
hosts, shared team servers and distributed execution. Keep the host/client
boundary testable now; don't make these features prerequisites for v4.
