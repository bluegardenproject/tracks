# Tracks Core and its clients

**Decided:** a headless Core with a versioned Tracks API, a first-class
terminal client and Tracks-owned execution. The first deployment is local.
The boundaries below are proposed; they are not a wire format or a package
layout.

```text
Terminal (Go, Bubble Tea)          Future web, desktop and phone clients
         |                                      |
         +----------- Tracks API ---------------+
                          |
                  Core (Go, headless)
             /            |             \
    Stations, runs    Agent adapters    Repos, worktrees
    Relay, policies       |             and services
           |              |                 |
    Durable state    Execution supervisor --+
                          |
                Processes and terminals
```

## One host owns the work

Core owns the state of work on its host. It can create a worktree, run
an agent, accept a decision and advance a workflow with no client attached.
Start with SQLite for durable state. Give Tracks, runs and sessions stable
IDs; a process ID, socket or pane number is never the identity of the work.

Terminal owns layout, navigation, focus and rendering. Use Charm v2 and the
existing theme tokens. Closing a view detaches it. Stopping an agent,
ending a Track and cancelling a run are separate operations, each with
its own consequences for outstanding work.

### Execution and recovery

Run a small supervisor outside Core's process. It owns child processes,
exit status, terminal state and bounded scrollback. It knows nothing about
Stations, approvals or which assignment to retry. Core reconciles its
durable records with the supervisor's live sessions on reconnect.

| Interruption | Expected result |
|---|---|
| Client disconnects | Processes and orchestration continue. A new client gets current state and can reattach. |
| Core restarts | Live processes stay with the supervisor. Recover outstanding decisions and reconcile exits before dispatching more work. |
| Supervisor is lost or host reboots | Don't assume a process survived. Show interrupted work and use supported resume paths or ask for recovery. |
| Result of an external action is unknown | Check what happened before retrying. Never blindly repeat a push, comment or merge. |

Prove that reconnecting restores a usable interactive screen, not just a
log of printed lines. Test alternate screens, cursor position, Unicode,
paste, resizing and scrollback. A library choice depends on those tests
and on macOS and Linux packaging.

### Agent adapters

Support three execution shapes:

- Interactive CLIs use a pseudoterminal (PTY). The client displays the
  session and forwards input when attached.
- Checks and services normally need a process, output streams and an exit
  status, not a terminal or a visible window.
- Where supported, structured CLI, SDK or protocol events supply agent
  state, tool activity and requests for input directly.

Normalize events in the engine adapter. Keep engine-specific hooks,
terminal inspection and input delivery there as compatibility paths. A
workflow shouldn't need to recognize a permission dialog by its pixels.
Unknown state is not success. A process exit is not proof of a deliverable.

## Client contract

Use one contract for commands, state queries, event subscriptions and
interactive terminal streams. A client first negotiates a supported API
version and discovers capabilities. Unsupported optional features can be
hidden; incompatible versions should fail clearly before changing state.
The API version is independent of the product version.

**Proposed:** start with a local Unix socket. On reconnect, read a snapshot
and follow changes from its revision. If history has expired, refresh the
snapshot. Keep high-volume terminal output separate from durable decisions
and workflow events. A slow viewer mustn't block an agent or other viewers.

**Open before multiple clients:** who has input control, how viewers agree
on terminal size and how to prevent two answers to one pending decision.

### Future remote operation

Install Core, the supervisor, Claude Code or Cursor CLI, Git, repository
dependencies and provider access on the server. Worktrees and execution
stay there. A laptop or phone can disconnect while work continues on
the running host. No desktop session, developer laptop or Tracks cloud
service should be required on that path.

Remote access is opt-in. A native client could tunnel over SSH; a browser
needs an authenticated web endpoint, for example HTTPS and WebSocket
streams. Authorize actions on the host, including viewing output, sending
input and approving decisions. Keep provider credentials on the host.
Transport, authentication and deployment are open. Sharing one person's
server across devices does not imply a multi-user trust model.

## Where workflow logic lives

[Plugins v2](PLUGINS.md) keeps domain behaviour in installable packages.
Core resolves the Station's catalogue and presents it through the API to
agents and clients. Clients render actions and inputs without hardcoding
each integration. Core checks whether the caller can use them.

The [workflow engine](WORKFLOWS.md) distinguishes the resolved definition,
the task-specific plan and the record of attempts. A static definition
can prescribe a loop. An adaptive one can let the Main Track revise the
work split. Core still knows which revision needs review, which checks
are pending and who may approve a change of scope. The Relay carries
evidence and questions; a message body alone cannot authorize an action.

**Open:** the executable step contract, how Core validates plan changes
and how clients follow them. The design doesn't prescribe a wire format,
plugin language or database schema.
