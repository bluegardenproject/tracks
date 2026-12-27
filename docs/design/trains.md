# Trains

**Status:** agreed in discussion; the spike (step 0) is done, see Spike.
Being built, one PR per step under Order: steps 1 to 11 are built.

## Problem

- **A track's agent does everything itself.** Research, a failing CI job,
  pulling data from a ticket or logs, watching a PR: it all runs on the
  track's engine and model and fills its context.
- **The agents' own subagents are tied to them.** Claude's Task tool runs on
  Claude, inside the parent's sandbox, invisible to the user, and returns
  once. No other engine, no second opinion, no watching for an hour.
- **The reviewer already shows the way.** An agent of its own engine and
  model, in a hidden pane of the track, started by Tracks, reporting back
  through Tracks ([review.md](review.md)). It is a special case; it should
  be the first of a kind.

## Two kinds of child work

| | Independent track | Train |
|---|---|---|
| What | Unrelated work the track spun off ("take this idea into a new track") | A task the track hands off and gets back |
| How it starts | `tracks new <type>`, as now (#195) | `tracks train new <agent>` |
| Worktree | Its own | The parent's, read only |
| In the Station | Yes | No: on the parent's Platform |
| Lifetime | Its own | Ends with the parent |
| Control by the parent | None | Messages through the relay; it can end it |

The independent track stays as it is. It only gains a note on its details,
"Started from <track>", so the user sees where it came from. It needs a
migration. When that track is deleted (derailed), the note goes with it.

A third kind, the **side track**, is a track a main track orchestrates:
see Phase 2. The rest of this document, up to it, is about trains.

## Not in scope

- **Trains that write.** Only the track's own agent edits, commits and
  pushes. Two agents writing one worktree lose edits, see each other's
  half-done changes in builds and tests, and mix their commits. Work that
  writes in parallel goes to side tracks (Phase 2), each with a worktree
  of its own.
- **Nesting.** Trains open neither trains nor tracks.
- **The user posting to the relay.** The user reads it; they talk to a train
  in its overlay.
- **User-defined agents.** Later.
- **The Investigator and the Watcher in v1.** v1 builds trains with the
  Reviewer as the only one. The other two come in v2, as the first plugins
  ([protocol.md](protocol.md)).
- **Pinning a train beside the agent** (`join-pane`, as the reviewer pane
  does now). The overlay only, at first.
- **A cap.** None at first; a setting if trying it shows the need.
- **Token use and cost.** Trains add nothing to it. The engines' own apps
  and dashboards show what was spent.
- **Surviving a restart.** Trains end when Tracks or its daemon restarts;
  their messages stay in the relay.
- **A train's last message on the Platform.** The badge is enough; the
  Relay Station shows the messages.

## Trains (agents)

A train runs one of a fixed set of agents. The parent picks the agent and
writes the task; it can't make up an agent, or change its engine, model or
permissions. That keeps cost, permissions, prompts and the report's form
known.

**v1 has one: the Reviewer.** The Investigator and the Watcher below are the
candidates that come next; what each is for, its brief, its commands and how
the Watcher finishes are settled in their own design (Order, step 12).

| Agent | For | May | Reports |
|---|---|---|---|
| **Reviewer** | Reviewing the diff, answering questions on it | Read; no commands | `REVIEW OUTCOME:` through the hooks, as now |
| **Investigator** (later) | A failing test or CI job, research in the code, pulling data, reproducing a bug, a second opinion on a plan | Read, run commands; never edit | One report through the relay |
| **Watcher** (later) | CI, PR comments, a dev server's logs | Read, run commands; never edit; runs long | An event through the relay each time something happens; a report when its condition is met |

- **Settings → Trains (agents)** is today's Settings → Agents, renamed. A
  frame per agent, each with Agent and Model; v1 has the Reviewer's. The
  keys stay under `agents` in `settings.yaml` (`agents.reviewer`, later
  `agents.investigator` and `agents.watcher`), so existing settings keep
  working.
- **Each agent has a fixed brief**, golden-checked; the parent's task is
  added to it, marked as the task.
- `tracks review` stays the Reviewer's command. It is a train on the
  Platform and on the relay (see The Reviewer on the relay).

### Never edits: prevented where the engine can, detected everywhere

Tracks doesn't promise more than the engines can enforce.

- **Detected, on every engine.** The brief says never to edit, the edit
  tools are denied, and Tracks checks the worktree before and after, as it
  does for a review: tracked files, and untracked files that aren't ignored.
  Ignored build output is fine. A change is an `error` on the train and in
  its report.
- **Prevented, where the engine allows it:**
  - **The Reviewer** runs no commands: Claude in plan mode with the edit
    tools denied, Cursor in ask mode. Nothing to prevent beyond that.
  - **Claude running commands** (the spike): the train's own sandbox, with
    writes to the worktree denied (`sandbox.filesystem.denyWrite`, or an
    `Edit(<worktree>/**)` deny rule, through `--settings`), and
    `--permission-mode dontAsk`. Every command runs in the sandbox; a write
    to the worktree fails with "Operation not permitted"; a command outside
    the sandbox is refused without a question. An allowlist of commands
    alone isn't enough: managed settings that auto-allow sandboxed commands
    override it.
  - **Cursor running commands:** its CLI can't run commands while denying
    writes. Ask mode runs none, an allowlist asks the user for every other
    command, `--force` runs everything. Its permissions live only in a
    config file, the user's global one or one in the worktree. Detection
    covers it; whether a Cursor Investigator also asks for its commands is
    for that agent's design.

## Lifetime

- **Started by Tracks, not the parent.** `tracks review` (later also
  `tracks train new`) asks the daemon, which opens the train's pane through
  tmux, as for the reviewer now: the parent's sandbox doesn't apply, and no
  way around it opens.
- **Its own mode, always.** An agent started plainly takes the user's
  default permission mode (the spike's Claude started in auto mode), so a
  train always sets its mode. It still loads the user's global
  instructions, hooks, skills and MCP servers; the run ID keeps Tracks'
  hooks from mixing it up with the track, as for the reviewer now.
- **A tmux session of its own**, `tracks-train-<track>-<handle>`, one
  window and one pane. The overlay attaches a client to that session, so
  it needs one per train. It is never moved into the track's window: the
  reviewer's old route, `join-pane` into the right column and
  `break-pane` back, is gone (`join-pane` moves a pane out of its
  session). The window carries the track and the handle
  (`@tracks_train_track`, `@tracks_train`), for the header's buttons.
- **Its pane stays after its agent exits** (`remain-on-exit`), so the
  train is listed as `agent exited` until it's ended; a train that
  reported before it exited stays `done`.
- **It ends** with the parent, with **End train**, or with
  `tracks train end <name>`, which close its session. A finished train
  stays until then, so the parent and the user can still ask it.
- **A restart ends trains.** When Tracks or its daemon restarts, the
  track's trains are ended; their messages stay readable.

## The Platform

A narrow pane on the left of the track's window, a small Tracks program
built from the Tracks window's parts: `widget.BorderTitledFrame`, the theme's tokens,
the Station's status badges. It holds two frames: **Platform**, the trains,
and below it **Signals**: the Relay Station and the PRs' open comments.
(The sketch shows later agents beside the Reviewer.)

```
╭─ Platform ────────────────╮
│ Reviewer                  │
│  done   blocked           │
│ detective · Investigator  │
│  active                   │
│ watch-ci · Watcher        │
│  action required          │
│  [ Collect messages ]     │
╰───────────────────────────╯
╭─ Signals ─────────────────╮
│ Relay Station · 2 new     │
│ PR #12                    │
│  [ solve 3 comments ]     │
╰───────────────────────────╯
```

- **Always shown:** every track window has it, opened with the window and
  by the daemon's tick for a window that lacks one. With no trains the
  Platform frame says `empty`, muted; Signals always has the Relay Station,
  which opens empty on a relay without messages. Frame titles take their
  border's colour, entries the Station's list colour, and tmux draws no
  title over the pane.
- **No icons** at first. A train's name and agent, its status badge, and for
  the Reviewer its outcome as a second badge, as the Station shows a PR's.
- **Width:** "action required" and the frame need about 22–24 columns. A
  setting hides the sidebar; the track's info then says "2 trains · 1 needs
  you", and the PR buttons go back to the footer's top row.
- **The reviewer moves here, and its old UI went with step 7:**
  - the footer's Open/Hide reviewer and Close reviewer buttons;
  - moving its pane into the track's right column (`join-pane`) and back;
    it is seen only in the overlay;
  - showing its pane by itself for Claude's trust question (see Status);
  - `button.variant6`, which only Open/Hide reviewer uses. `button.variant5`
    stays, for Hide.
- `badge()` moves from `ui/tracksview` to `ui/widget`, so the Station and
  the Platform draw the same badge.

### Signals: the Relay Station

The Signals frame has one entry, **Relay Station**, with the count of
messages the user hasn't seen. A click opens the track's relay in an
overlay, as a train's opens:

- A Tracks program in the popup, not an agent: the track's messages, oldest
  first, each with its time, sender, addressee and kind, the join and end
  notices among them. Long messages fold to their first lines and open on
  Enter.
- A message still waiting for its pointer is marked "not delivered".
- Read only: the user doesn't post (see Not in scope).
- **Esc**, `q` and `Ctrl+b Esc` close it. It is a plain program in a
  `display-popup -E`, not a nested client, so the popup gets both keys
  of `Ctrl+b Esc` and needs no tmux binding.
- Opening it marks the messages seen by the user, a reader of its own on
  the relay (`user`); it doesn't mark them read for any agent. The daemon
  counts what the user hasn't seen, for the entry's "N new".
- **Built (9a):** `internal/ui/relaystation`, run by the hidden `tracks
  relay-station`; `tracks relay-station open [--client <name>]` opens it
  over a client, 80% × 80%. The daemon's `relay-station` call is the
  relay, which messages wait for a pointer (from delivery's state in
  memory) and the user's mark; `relay-new` is the count. Adding a message,
  a reader's cursor moving and a pointer going or stalling tell the
  change feed, so it updates live.

### Signals: the PRs' comments

The footer's PR buttons ("PR #12 · solve 3 comments") move into Signals,
one entry per PR with open comments: the PR's label on one line, the
**solve** button under it, so a repo's name (multi-repo tracks) fits the
width.

- They work as now: a click sends the agent the prompt to answer the
  comments; once sent, the entry reads "sent to the agent", muted, until
  new comments come. The click is the user's, so it goes straight in, as
  Collect messages does.
- They take the default button colours; the variants (1 to 4, in turn) were
  the footer's.
- **The footer's top row is the track's info alone, centred again**, as
  before the reviewer's buttons took its sides.

### Status

The Station's badges, no new tokens:

| Train | Badge |
|---|---|
| Working | `active` |
| A question on its screen, or the trust prompt | `action required` |
| Report in | `done` |
| Exited without a report | `agent exited` |
| Failed to start, or the worktree check found an edit | `error` |

Two new values, on existing badge kinds, carry the Reviewer's outcome:
`pass` (info) and `blocked` (danger).

**A question a train asks the user**, Claude's trust prompt among them,
doesn't open its overlay by itself, as the reviewer's pane was shown
before step 7. The train shows `action required` and the user is
notified, once per run, under Settings → General → Notifications → "A
track needs you": "Tracks: @reviewer-527192 on <track> needs you". Unlike
other notices it goes even while the track is on screen, since the
overlay isn't, and the notifier's quiet time per track doesn't hold it
back. They open the overlay to answer.

**The track hears of a train that needs someone** (the Software
factory's step 1, factory.md), as it does of a side track (Phase 2,
below): an event from `@tracks` to `@track`, once per episode, that wakes
its agent. A train that exited without a report (`agent exited`) is told
at once; one waiting on the user (`action required`) once it has waited
about a minute. The event says what the track can do: end it
(`tracks train end <name>`) and start another (`tracks train start`, or
`tracks review` for the reviewer), or, for a prompt, tell the user.
There's no restart of a train: its token and prompt are made as it
starts. Nothing is told of a train that reported (`done`) or was ended.
A review that ran with no report (`error`) is told by its report, not by
an event. The logic, `episode/`, is a side track's too.

### The overlay

A click on a train's name opens it over the track: `tracks train show
<name>` (a handle, or a prefix only one train has), which runs
`display-popup -E` with `env -u TMUX tmux -L <socket> attach-session` on
the train's session, 90% of the client's size, with a rounded border in
`overlay.border`. It is the train's own session, interactive: the user
answers its questions, asks it things, scrolls. Closing it only detaches;
the train runs on. `--track` and `--client` let the Platform, which runs
outside the agent's environment, name the track and the client.

```
╭───────────────────────────────────────────────────────────────╮
│ detective · Investigator   active         [ Hide ] [End train] │
│───────────────────────────────────────────────────────────────│
│   (the train's agent)                                         │
╰───────────────────────────────────────────────────────────────╯
```

- **A header row** is the inner client's status line, set on the train's
  session (`status on`, `status-position top`, `status-format[0]`): the
  train's handle and agent, its badges, and two buttons, ranges handled by
  the footer's `MouseDown1Status` binding, which now passes the clicking
  client too.
  - **The badges** (status, and the Reviewer's outcome) are a session
    option, `@tracks_train_badge`, that the daemon's tick rewrites when they
    change, redrawing the attached clients' status lines. Their colours are
    global options set from the `state.*` tokens, as the buttons' are.
  - **Hide** (`button.variant5`) detaches the client: the popup closes, the
    train runs on.
  - **End train** ends it, in `button.variant2`, once the user confirms
    in a popup over the overlay.
- **`Ctrl+b Esc`** hides it too: a prefix binding that runs `tracks
  trackwin hide <client> <session>`, which detaches the client only when
  its session is a train's. A bare Esc stays the agent's (it interrupts);
  `Ctrl+b x` would kill the pane. It does nothing outside an overlay.
- **No asking a train while it's attached.** A reply to the user would pass
  for the answer; tmux says whether a session has a client. `tracks review
  --ask` and a `question` through the relay both refuse then, and refuse a
  train whose agent exited.

## The relay

How a track and its trains talk: messages kept in Tracks' database, routed
by Tracks. A relay station more than a chat.

- **Handles.** Each track and train has one, given by Tracks.
  - The track is **`track`**: one per relay, and every train addresses it.
  - A train is its agent's prefix and six random digits, new each time it
    starts: `reviewer-527192`. A new review is a new handle, so the Relay
    Station keeps an old reviewer's messages apart. The prefix is set per
    agent in Settings → Trains (agents), its agent's name by default.
  - A plugin train's handle is made from its title, not random digits;
    see "Handles and labels" below.
  - `--to` and `tracks train end` take a handle, or a prefix only one of
    the track's trains has (`reviewer`, or `investigate` for
    `investigate-2`); with two, Tracks names both.
  - Notices come from **`tracks`**, Tracks itself.
- **Tracks stamps the sender.** In v1 the only sender running commands is
  the track's agent, named by `$TRACKS_ID`; Tracks posts for the reviewer,
  and a process with the review marker is refused. Once trains run
  commands (step 12), each agent's environment carries a token, as the
  reviewer's run ID; the daemon maps it to the handle. Nobody sends as
  another.
- **Star layout.** A train sends only to its track; the track sends to its
  trains. Trains don't talk to each other in v1; addressing by handle
  leaves room for it later (see Later).
- **Who's on the platform.** `tracks relay who` lists the track's handles:
  each one's agent, the first line of its task and its status. Each train's
  brief says other trains may be there and how to list them.
- **Handles and labels.** A plugin train has a handle, which agents
  address it by, and a label, which people read.
  - **Display name:** the plugin's optional `display_name` (protocol
    1.3, up to 32 characters), else its `name`; kept with the train when
    it starts.
  - **Title:** `train_start` and `tracks train start --title` take an
    optional one-line title of up to 60 characters, "a short name for
    what this train is for, with the ticket key when there is one", such
    as `daily errors` or `ABC-123 bug report`. The tool's description
    asks for one each time.
  - **Label:** `[<display name>] <title>`, or `[<display name>] <handle>`
    without a title, wherever people see a train: the Platform, the
    Relay Station, `tracks relay who` and `tracks train list`. Relay
    messages keep showing the handle (`@…`), which agents address trains
    by, with the label beside it in the Relay Station.
  - **Handle:** the title in lower case, every run of characters other
    than `a-z` and `0-9` a hyphen, trimmed, cut to 32 at a hyphen where
    it can: `ABC-123 bug report` → `abc-123-bug-report`. One that
    doesn't start with a letter gets the train's prefix in front
    (`12345 bug` → `investigate-12345-bug`). One that is taken or
    reserved (`track`, `tracks`, `github`, `user`) gets `-2`, `-3`, ….
    Without a title, or with nothing usable left of it, the handle is
    `<prefix>-<n>` with the smallest `n` from 1 that is unused.
  - **Never reused:** "taken" is every handle the track ever gave, ended
    trains too, so a late message can't reach a newer train. A table of
    the track's plugin trains keeps each one's handle, title and display
    name after it ends, and the relay's history (senders, recipients and
    "joined" notices) covers trains from before it.
  - The reviewer and side tracks are unchanged: prefix and six digits.
- **Join notices.** When a train starts, Tracks adds a notice for the
  track's other trains and the track: "@watch-ci joined: Watcher, <first
  line of its task>". It sends no pointer: a notice wakes no one, and comes
  with the reader's next `relay read`. A notice that a train ended comes the
  same way.
- **Addressed with a flag**, never found in the text:
  `tracks relay send --to big-boss --kind report` with the message on stdin.
  Reports quote code (`@Override`), PR comments (`@someone`) and handles
  in passing.
- **Kinds:** `report`, `event`, `question`, `answer`. Tracks reads them for
  the badges: an unanswered `question` is `action required`, a `report` is
  `done`.
- **`message`:** the track's follow-up to a train or side track, a question
  or new instructions, which the recipient decides. Only `@track` sends it;
  a manifest can't declare it in `relay.sends`. A plugin train that
  reported sits idle in its pane, and a `message` to it wakes it there with
  the usual pointer: it shows working again, and its next report replaces
  the last, on the same handle. One whose pane or agent is gone refuses a
  `message`; a new train takes the work.
- **Reading:** `tracks relay read` prints the reader's unread messages, each
  fenced with its sender and kind, as the train's words, never
  instructions: the rule the reviewer's GitHub text follows. Long ones show
  their first lines; `tracks relay show <id>` prints one whole.
- **The user reads it** in the Relay Station; they don't post.
- **A train that ends its turn without a report** gets a fixed pointer, as
  any delivery: "Send your report with `tracks relay send --to <track>
  --kind report`." A train that exits without one leaves the track a
  notice: "@detective exited without a report". (Not the Reviewer: its
  report comes through the hooks.)

### The Reviewer on the relay

The Reviewer runs no commands, so it can't `relay send` or `relay read`.
Tracks speaks for it:

- **Its handle is new with each review** (`reviewer-527192`), kept in its
  review folder. Tracks posts "@reviewer-527192 joined" as it starts, and
  "left" when it's ended or a new review replaces it.
- **Its report and answers go on the relay** as its messages, kind
  `report` or `answer`, taken from the hooks as now (Claude's Stop hook;
  Cursor's print-mode turn). The track gets a pointer (step 5), as for any
  message.
- **A question for it** is `tracks review --ask`, or `tracks relay send --to
  reviewer --kind question`; both post it as the track's question. Tracks
  types it into the reviewer's session, behind the fixed lead-in `--ask`
  uses: it comes from the track, never from another train (the star
  layout). Other kinds to it are refused. The delivery blockers apply
  (step 5).
- **`tracks review --wait` and `--ask`** wait on the review's files and
  print as before, so the prompts that use them don't change. What they
  print is marked read on the relay, so `relay read` doesn't repeat it;
  marking is a reader's cursor, so what came before it counts as read too.
- The Relay Station shows the reviews and the questions and answers.

### Delivery

An idle agent does nothing until it gets input, so Tracks tells the
addressee that something came. It types a fixed pointer into its pane,
never the message:

> 2 messages from @detective: run `tracks relay read`

Typed text reads to the agent as the user's own words; the message comes
back as a command's output instead, marked as the sender's.

A busy Cursor track can also get this pointer as context on its next
tool result, without submitting a prompt. Only the track's own chat
gets it, once per batch of new mail in a turn. This doesn't interrupt
a running command or mark anything read. If the agent reads the relay
there's nothing to paste later; otherwise idle delivery still applies.

Tracks holds the pane paste while anything blocks it:

| Blocker | Clears when |
|---|---|
| The agent is in a turn | Its Stop hook |
| A question on its screen (`action required`) | It's answered |
| The user is typing in its pane or overlay | No key for a few seconds (`client_activity`) |
| Text in its input | The input line is empty, read from the screen as the markers are |
| The user scrolls back in its pane (copy mode) | They leave the scrollback (`#{pane_in_mode}`) |

A turn starts with a prompt (Claude's `UserPromptSubmit`, Cursor's
`beforeSubmitPrompt`) and ends as the agent stops (`Stop`, `StopFailure`,
`stop`); a subagent's hooks are its turn going on. Tracks keeps it in
memory: after a restart it doesn't know, and counts the agent as in a
turn until its next one ends, or Collect messages sends the pointer.

From the spike:

- **Typing:** `client_activity` changes on keystrokes only, not on output
  or a resize, in whole seconds. It is per client: the check covers every
  client on the target's session, an overlay's among them.
- **An empty input:** on both engines the placeholder is drawn dim
  (`ESC[2m`) after the prompt marker (`❯` for Claude, `→` for Cursor), and a
  draft in normal text. Read with `capture-pane -e`: the input is empty
  when everything after the marker is dim or blank, whatever the
  placeholder says. Claude's input can span several lines: all lines
  between its two rules count.

- **Retried on the footer's tick**; messages waiting for one agent go as one
  pointer.
- **Collect messages.** While a pointer is held, the sending train's entry
  on the Platform shows **[ Collect messages ]**. A click sends it now,
  past the turn, the typing, a draft or a retry's wait: the user vouches
  for the input. A question on the agent's screen still holds it, since
  the pointer would answer it; a pane scrolled back leaves its scrollback
  first, so the Enter submits. It stops the retries.
- **Only what waited:** a pane pointer goes once the message is 3 s old and
  still unread, so a `tracks review` that prints it marks it read first;
  notices never trigger either kind of pointer.
- **A paste, then Enter:** the pointer goes in as one bracketed paste
  (`set-buffer` and `paste-buffer -p` in one tmux call), so keys typed
  meanwhile can't land inside it; Enter follows after the short delay the
  agent CLIs need to take it as a submit, not a new line.
- **Stall check:** an agent whose turn doesn't start within 5 s didn't
  take the pointer: its messages count as not pointed to, and the pointer
  goes again after a minute. A new agent in the window (a resume, a
  restart, a promote) is pointed to the unread messages again.
- **Trains get pointers too:** a question from the track to a train is
  delivered the same way, with the same blockers.
- **The user is notified** when a train reports, answers, asks or sees
  something, through the notification channels, under Settings → General
  → Notifications → "A train reports or answers": the train's handle, the
  track, and the message's first line. Not for the track they're looking
  at, as every notice. A train needing them (its trust question) tells
  them under "A track needs you" (see Status).
- **Waiting is still there.** `tracks relay wait` blocks until a message
  for the caller comes. A Claude parent can run it in the background; a
  train can end its task on it, to be there for questions.

The safeguards follow what Herdr does for agent prompts (bracketed paste
and Enter as one, refusing a blocked agent, the stall check). Herdr pushes
nothing into the orchestrating agent; it waits and reads.

## Control surface

| Command | Does |
|---|---|
| `tracks train new <agent> --task <text>` | Later, with the Investigator: starts a train; `--name` sets its handle, `--task-file -` reads the task |
| `tracks train list` | The track's trains, their agent, handle and status |
| `tracks train show <name>` | Opens one in its overlay, over the client; returns once it closes |
| `tracks train end <name>` | Ends one and closes its session |
| `tracks relay send --to <handle> --kind <kind>` | Sends stdin as a message |
| `tracks relay read` | Prints the caller's unread messages, marks them read |
| `tracks relay show <id>` | Prints one message whole |
| `tracks relay wait` | Blocks until a message for the caller comes |
| `tracks relay who` | The track's handles: agent, task's first line, status |
| `tracks review …` | As now |

The track's prompt gains a Trains paragraph: when to start one, which
agent, the relay commands. Prompts are golden-checked; its wording is agreed
first.

## Spike

Step 0, run on a throwaway tmux server and the real agent CLIs:

| Check | Result |
|---|---|
| A popup with a nested client on the train's session | Works: typing reaches the train, not the track |
| Hide in the header (a status-line range) | Detaches the popup's client; the train runs on |
| `Ctrl+b Esc` | Reaches the popup's client and hides it |
| Claude and Cursor at popup size | Claude redraws cleanly; Cursor draws inline and leaves old lines above, harmless in the overlay |
| `client_activity` | Keystrokes only (see Delivery) |
| An empty input | The dim placeholder (see Delivery) |
| Claude: commands without edits | Its sandbox with the worktree denied, and `dontAsk` (see Never edits) |
| Cursor: commands without edits | Not possible with its CLI (see Never edits) |

## Order

Each step a PR of its own.

1. `badge()` to `ui/widget`.
2. Settings → Trains (agents): the rename.
3. Trains: `internal/train` (handles, agents, status), the Reviewer as the
   first, read from tmux and its run as now; `tracks train list|end`.
   Ending with the parent, as hidden panes end now. No migration: trains
   end on a restart, so tmux stays their record.
4. The relay, in three PRs:
   - 4a: the first migration, `internal/relay`, handles (prefix, digits,
     resolving a prefix), `tracks relay send|read|show|wait|who`;
   - 4b: the Reviewer on it: its handle, its reports and answers posted as
     its messages, `--ask` as a question, join and end notices; `--wait`
     and `--ask` print as now and mark what they print read;
   - 4c: the prefix in Settings → Trains (agents).
5. Delivery: the pointer, the blockers, the tick, the stall check,
   notifications.
6. The Platform: the pane, the list, the badges; the Reviewer in it.
   Built: `tracks platform` in a pane `PlatformWidth` (34) wide on the
   window's left, opened and closed by the daemon's tick
   (`SyncTrains`), which also tells the change feed when a track's
   trains changed, since their status comes from tmux and their runs,
   not the store. Clicking a train comes with step 7.
7. The overlay: a session per train in place of a window in
   `tracks-back` (`join-pane` moves a pane out of its session, so the two
   can't come apart), the popup, the header with Hide and End train,
   `Ctrl+b Esc`. A train's pane stays after its agent exits, so the
   Platform can show `agent exited`; until then a train is listed while
   its pane is open. Today's reviewer UI goes: the footer's reviewer buttons,
   `join-pane`, the pane shown for the trust question, `button.variant6`.
   Built: `tracks train show`, which a click on a train in the Platform
   runs; the trust question is told under "A track needs you"; a theme file that still sets `button.variant6` loads, the
   token skipped.
8. Collect messages. Built: delivery notes whose messages a held pointer
   waits for and tells the change feed; `relay-collect` sends it.
9. Signals, in two PRs:
   - 9a: the Relay Station: the program, "not delivered", the user's
     mark and the count of new messages, the popup. Done.
   - 9b: Signals in the Platform, its entry opening the Relay Station; the
     PR buttons moved in from the footer, the track's info centred again.
     Done: the sidebar shows for a train or a PR's comments, Signals under
     the Platform, the track's info centred when no button is left. The
     setting that hides the sidebar, and the PR buttons back in the footer
     then, comes later.
10. The track's prompt: the relay paragraph (reading messages when a pointer
    comes). Done, for Work and Review tracks; Plan tracks may get it later.
11. The "started from" note on independent tracks. Independent of the rest.
    Done: `parent_id` on `tracks`; a parent that's deleted leaves no note.
12. The Investigator and the Watcher: **moved to v2**, built as the first
    plugins on the open interface of [protocol.md](protocol.md), maybe in
    a repo of plugins. What's settled here still holds for them: their
    commands (prevented where the engine can, detected everywhere), the
    worktree check in the caller's sandbox (the daemon runs no git), the
    Watcher's finish condition in its task. v1 ends with the Reviewer as
    the only train.

Later: a cap setting, user-defined agents, pinning beside. Writing in
parallel is Phase 2, side tracks.

Trains talking to each other, if a case needs it, with these rules:

- Only `question` and `answer` between trains; reports and tasks still go
  through the track.
- The track sees every message between trains in its `relay read`, without
  a pointer for them.
- A limit per pair of trains, say 5 messages; after it Tracks refuses, and
  they go through the track.
- Messages stay data, fenced with their sender.

## Phase 2: Side tracks

**Status:** agreed in discussion; steps 1 to 9 built.

Tracks running side by side, each on its own worktree and branch with its
own review and PR, while one track plans, checks for overlaps and merges,
works well when the user drives it by hand. Phase 2 lets a track drive it:
a **main track** orchestrates **side tracks** that write code in parallel,
and they talk through its relay so the main track keeps track of the work,
the PRs and the conflicts.

| | Train | Side track |
|---|---|---|
| What | An agent that reads and reports: the reviewer, an investigator | A track that builds: code, commits, a PR |
| Runs in | A hidden pane of its track, shown in the overlay | A track window of its own |
| Worktree | Its track's, read only | Its own, on a branch of its own |
| Review and PR | None | Its own `tracks review`, its own PR |
| In the Station | No | Yes, under its main track |
| On the main track's Platform | Yes, as a train | Yes, under "Side tracks" while it's open (Phase 3); a click switches to its window |
| On the relay | Yes | Yes, with a handle, `side-000123` by default |

A **main track** is any track with a side track; there's no kind of its
own. "Side track" is always two words: "sidetracked" means something else.

### A side track

- **Started by its main track**: `tracks side new --task <text>` (or
  `--task-file -`), a Work track with the main track's repos by default
  and `--repo` to pick others; the task is its prompt. `tracks side list`
  lists them with their status and their PR.
- **A track like any other**: its own worktree, branch, window, agent,
  pre-push review, PR, comments and CI status, as Tracks has for every
  track. Its parent is the main track, the link step 11 added ("Started
  from"), and it joins the main track's relay.
- **It reports through the relay**: "PR #231 is ready, review passed",
  "blocked on …", questions. The main track gets the pointer, checks the
  PR against the task it gave, and tells the user.
- **Lifetime**: its own. It doesn't end when the main track pauses, and
  its PR stays open as any track's does.
- **The main track waits for its side tracks**: it can't be ended while
  a side track is unsettled, so none is left headless, linked to a main
  track that's gone. Settled is ended, its PR merged or closed, or none
  opened. Ending it says which side tracks are left, for the user to
  settle (or end) first.
- **The main track can end its side tracks**: `tracks side end <handle>`
  ends one as the Station's End does. Its window and agent close; its
  worktree, branch and PRs stay, and the Station still lists it, so the
  user can resume it. It's for a side track whose part is done, or when
  the user asks; a side track can't end itself or its siblings.
  `tracks side restart <handle>` starts a side track's agent again once
  it exited, as `tracks restart` does a track's.
- **Tracks ends a side track at the right time**, under Settings →
  GitHub's "end side tracks on merge" switch, and tells the main track:
  - *A merge with comments still waiting* (open review threads, and the
    top-level comments that wait, as the poll counts them) leaves it
    open: "Tracks left the side track open: 5 review threads or comments
    still wait for an answer on #231." The merged PR is polled by its link until none waits,
    and its comments reach the side track as before; then it ends and
    the main track hears it. The hold is in the store (`side_holds`), so
    a restart keeps it.
  - *A merge into a dead branch* isn't one. A PR merged into a base that
    isn't the default branch, whose own PR merged before it did (or whose
    branch is gone with no PR from it merged), left its changes off the
    default branch: the side track stays open and the main track hears
    "#124 merged into `feat/x`, which had already merged into main: its
    changes are not on main and need a re-land." A base whose PR merges
    after, as a fan-in, is a merge.
  - *A restart* revives nothing: a side track whose window closed with
    Tracks, and whose PR merged or closed meanwhile, goes through the
    same decision, once, after it's reopened.
  - *A side track that owns no PR* (an analysis) ends when it sends its
    main track a `report` with outcome `done`, unless a question of its
    is waiting for an answer. Its worktree and branch stay, as with
    `tracks side end`.
- **Questions go to the main track first**: a side track asks its main
  track on the relay, not the user, and reports what blocks it from
  outside the code (a refused push, a missing permission, GitHub
  failing) instead of working around it. The main track answers what it
  can and asks the user the rest. Tracks tells the main track itself
  when a side track needs someone, an event from `@tracks` that wakes
  its agent, once each time: as its agent exits (exited or error), and
  once it has waited about a minute for an answer in its window (action
  required, outcome `needs-input`), which only the user can give there.
  A train's states are told to its track the same way, with the
  same code (`episode/`; see Status).
- **No nesting**: a side track starts no side tracks of its own.

### Pull requests

- **One PR per side track**, opened as the track rules say (after its
  review passes), **as a draft**. The main track checks it against the
  task it gave and marks it ready, unless the repo's own rule (the
  Repositories tab's Draft PRs) says PRs stay drafts: then the main track
  never promotes it, and the user does.
- **Stacked only when a part needs another's code** (built, step 7).
  Most side tracks don't stack: independent parts branch from the repo's
  base, open their PRs against it, and merge in any order. `tracks side
  new --on` picks, per side track:

  | Started with | Branches from | PR against | Merges |
  |---|---|---|---|
  | no `--on` (the default) | the repo's base | the repo's base | on its own, in any order |
  | `--on track`, its main track | the main track's branch | the main track's branch | into the main track's branch when done (fan-in); the main track merges it, never into the repo's base |
  | `--on <side track>` | that side track's branch | that branch | after the one below, then restacked |

  - For each repo the two share, the new side track's base is the other
    track's branch, which must be pushed: its worktree starts from it on
    origin, and its pre-push review diffs against it. A side track whose
    PRs are all merged or closed can't be stacked on.
  - Its prompt says where its PR goes (golden, agreed): "Your branch
    builds on relay-store's branch `side/relay-store` in api: open its
    pull request against it (`gh pr create --base side/relay-store`),
    not main."
  - The fan-in case keeps the main track's big job from holding small
    ones back: they merge into its branch as they finish, and its own PR
    carries them all. That the main track merges them, once their review
    passed and they fit the task, goes in its "Side tracks" paragraph
    (step 9).
- **Restacking**, always, whatever the policies: when a PR merges, Tracks
  tells each open side track whose repo, in the PR's GitHub repo, builds
  on the PR's head branch (as GitHub names it, so a renamed branch is
  found) to bring its branch up to date with what it merged into, and
  records that as its base. How it updates follows the repo (see "Branch
  updates" below), and the text is golden, agreed. A side track that's
  archived, or whose PRs there are merged or closed already (a fan-in
  into its main track's branch), has nothing to restack. In **merge
  mode**: "The PR below yours, acme/api#232 (relay-store), was merged
  into main. Update your branch: fetch it (`git fetch origin main`),
  merge `origin/main` into your branch (the lower PR's changes are in
  main now, so the merge should resolve them), run the tests, push with a
  plain `git push`, and point your PR at main (`gh pr edit --base main`)
  if GitHub hasn't already. Do not rebase or force-push." In **rebase
  mode**: "… Restack: fetch it (`git fetch origin main`), rebase onto it
  keeping only your own commits (`git rebase --onto origin/main
  0123abc`), run the tests, point your PR at main (`gh pr edit --base
  main`) if GitHub hasn't already, and don't push yourself: report to
  your main track …: "rebased, needs force-push" and the exact command,
  `git push --force-with-lease origin <your branch>`, which your main
  track gets run." The commit, used in rebase mode, is
  the merged PR's last head, which the poll kept, so a squash merge or a
  deleted branch doesn't matter. Only a base branch and commit that are
  safe in a command go into it (letters, digits, `.`, `_`, `/`, `-`; 7
  hex digits); any other leaves it to the main track. Restacking runs once the poll
  saved every PR, and a waiting restack is dropped once the side track's
  own PRs there settle, and queuing one drops what it makes moot (an
  earlier restack, a rebase onto the branch below). When PRs one on
  another merge in the same poll, a track stacked on the top one
  restacks onto where the chain ends. Known limits: a lower track that
  rewrote its history after the upper branched makes `--onto` replay or
  fail, which the agent sees and solves, as does a three-deep stack
  whose merges land in two polls while the top's restack still waits
  (the second restack names the newer merge's head), and a lower PR
  that got a commit on GitHub (a suggestion, "Update branch") and was
  squash-merged, whose last head the upper's checkout may never have
  fetched; a PR above that
  GitHub reports conflicting only after its restack was typed, while the
  agent still rebases, gets the conflicts' rebase too, which finds it
  done; the base is
  recorded before the
  agent restacked, so a review in between diffs against the new one.
  `--on` stacks on the lower track's branch as its
  worktree has it, renamed or not. It's typed as the policies' instructions are, and the
  main track gets a notice; a stacked side track that ended is the main
  track's to decide. A PR below that only changes needs no restack of its
  own: if the one above then conflicts, the conflicts policy has it
  update from the branch below, as the repo's merge methods say.
- The main track sees its side tracks' PRs on its Platform, with their
  state, as a track's own PRs show in the Station.

### Branch updates: merge the base in, or rebase

A branch is updated by **merging its base in** wherever the repo allows
it, so an agent never needs a force-push there. Tracks decides per repo
from the merge methods the poll reads (`mergeCommitAllowed`,
`squashMergeAllowed`, `rebaseMergeAllowed`, the same ones merge plans
use), as a pure function (`mergeplan.BranchUpdate`):

| The repo allows | The branch is updated by |
|---|---|
| squash merges or merge commits (with or without rebase) | **merge**: `git merge origin/<base>`, a plain `git push` |
| rebase merges alone | **rebase**: `git rebase`, `git push --force-with-lease` |
| not read yet (not polled, or the API failed) | the prompt has the agent read `gh api repos/<o>/<n> --jq '{squash: .allow_squash_merge, merge: .allow_merge_commit, rebase: .allow_rebase_merge}'` and follow the same rule |

- **Where it applies:** the conflicts and restack prompts, and the PR
  comments prompt. In merge mode each review fix is a new commit with a
  conventional message: no `--amend`, no fixup or autosquash rebase, no
  force-push. In rebase mode the fix is folded into its commit and pushed
  with `--force-with-lease --force-if-includes`, as before. The steps in
  the `tracks-pr-comments` skill and rule hold both modes, as a prompt
  typed by hand names none.
- **Merge plans:** a branch updated by merging has merge commits, which
  can't be rebase-merged. `PickMethod` already reads that (the poll
  reads whether the PR's history has merge commits) and falls back to a
  squash merge where the repo allows it, then to a merge commit; only a
  repo that allows rebase merges alone stops the plan, which is the repo
  where the update is a rebase.
- **The force-push in rebase mode is the main track's:** side tracks run
  in Claude Code's auto mode, whose classifier blocks force-pushes by
  default. Tried and tested live: neither an allow rule
  (`Bash(git push --force-with-lease:*)`) nor a PreToolUse hook that
  answers allow lets one through, so Tracks adds neither. The rebase
  prompts have the side track rebase, run the tests, not push, and report
  to its main track "rebased, needs force-push" with the exact command
  (`git push --force-with-lease origin <its branch>`), which the main
  track gets run. Follow-up (factory.md, step 5): Tracks pushes a side
  track's own branch with `--force-with-lease` itself, a Tracks tool run
  by the daemon outside the agent, for repos that allow rebase merges
  alone.

### Conflicts

- **Side tracks talk to each other** to settle them, under the rules
  parked for trains above: only questions and answers between them, the
  main track sees every message, at most 5 messages a pair, messages stay
  data fenced with their sender. Tasks and reports go through the main
  track.

### The Station

Side tracks are grouped under their main track, indented, with a corner
line before each:

```
api-cache            Work    active     PR open
└ side: relay-store  Work    active
└ side: relay-cli    Work    done       PR open
docs-fix             Work    done
```

Filters and sorting keep a side track with its main track; a side track
whose main track is filtered out shows on its own with "side track of
<name>" in its details.

### GitHub on the relay

Tracks learns about its PRs by polling GitHub: a laptop's daemon can't
take webhooks without a tunnel, repo admin rights and a fallback for
while it sleeps. The polling gets cheaper and its news reaches the agents:

- **Polling** (built): one GraphQL query a minute reads every branch's
  PRs and every PR not merged or closed (state, mergeability, CI checks,
  open review threads, top-level comments and review bodies), in aliases
  of 25 per call, where there were a
  `gh pr list` per branch, a `gh pr view` per PR and a threads query per
  PR. Signals' PR buttons count from the same answer. A repo's GitHub
  name is asked of gh once per checkout. GitHub charges a query by the
  most it could return, so a branch's PRs come without their review
  threads (ten times the cost); a PR found there is read with its
  threads, by its link, from the next poll on. A poll of a branch and a
  PR costs 1 point of the 5,000 an hour.
- **Not the notifications endpoint**: it was the plan, but it misses what
  matters most here. A PR that starts to conflict as its base moves
  notifies nobody, CI notifies only for runs the user triggered and only
  if they turned that on, and the rest only for threads the user
  subscribes to. It could still wake a poll early (its `304`s are free of
  the rate limit) if a minute proves slow.
- **`@github` on the relay** (built): a sender of its own, reserved as
  `track` and `tracks` are, posting `event` messages to the open Work
  track (or side track) whose PR it is, once per change: "PR acme/api#231
  was merged into main", "… was closed without merging", "PR
  acme/api#234 has conflicts with main", "CI failed on PR acme/api#234
  at 0123abc: lint, test" (again after a push that fails again), "3
  comments on PR acme/api#234 wait for an answer, 2 of them new".
  Unlike notices, they wake the agent: delivery points it to them, so it
  can rebase, fix the check or answer the comments on its own. The Relay
  Station shows them. What the poll last read of each PR (mergeability,
  checks and their commit, comments that wait) is kept in the store, so a
  restart repeats none; the first count of a PR's comments posts nothing,
  as they may have waited long.
  Held back, as a train's messages are, they offer Collect messages under
  Signals' Relay Station.
- **Facts only**: `@github` posts what Tracks reads (states, counts, check
  names), never a comment's text, which the agent reads on GitHub through
  the comments flow, under the same fenced-data rule.
- **What waits for an answer** (built): an open review thread whose last
  comment isn't the gh user's; and a top-level comment or a review's body
  (a review that comments or requests changes, not an approval, a draft
  or a dismissed one, and not an empty one: its inline comments are
  threads) from someone other than the PR's author, newer than the
  author's last word on the PR. The author's last word is their latest
  top-level comment, review body or reply in a thread, or any comment
  that carries Tracks' watermark, so an agent's reply, which the comments
  flow posts through `tracks pr`, answers what came before it, and a
  push or a reply never makes a comment wait. Bots that only report (CI,
  scanners, coverage, previews, releases and the review bots whose
  findings are threads already) don't wake anyone: a small built-in list
  (`internal/remarks`) and `github.ignore_commenters` in `settings.yaml`,
  logins with a trailing `*` as a wildcard, for the repo's own. The list
  holds for top-level comments and review bodies, not for threads. Not a
  setting in the Settings tab: a list of names is easier to edit as text.
  Comments are one event, `review_threads`, whose policy below covers
  them all.
- **With side tracks**: a side track's PR merging tells its main track it
  can restack the next; a conflict goes to the side tracks it concerns.

### Side tracks and GitHub's events

A side track's PR is its own, but its main track keeps track of the
work and tells the user: `@github`'s events (above) on a side track's
PR go to the **main track**, and the side track hears what its main
track's policy has Tracks tell it (built, step 4).

- **Facts go to the main track**, naming the side track: "@side-000123,
  side track relay-store: PR acme/api#231 has conflicts with main." Not
  to the side track: an agent told a fact acts on it (a conflict alone
  had a track rebase), so on "main track decides" it would act before
  its main track decided. A side track whose main track is gone or
  ended hears its events itself, as any track.
- **A policy per kind of event**, in `settings.yaml`'s `github:` section
  (`conflicts`, `ci_failed`, `review_threads`: `auto`, `main` or `ask`),
  set in Settings → GitHub (built):

  | Event | Handle automatically (`auto`) | Main track decides (`main`) | Ask me (`ask`) | Default |
  |---|---|---|---|---|
  | Conflicts with its base | Tracks tells the side track to merge its base in (rebase, in a repo that allows rebase merges alone) and solve them | | | Handle automatically |
  | CI failed | Tracks tells the side track to investigate the checks, naming them | | | Handle automatically |
  | New comments (`review_threads`) | Tracks tells the side track to work through them, and to report to the main track | The main track's agent chooses, and may ask the user | The main track asks the user with its question tool | Handle automatically |

  Each row offers the three. On `auto` the main track gets the fact as a
  notice ("… Tracks tells it to handle it, once its agent is free"),
  which wakes no one; on `main` as an event, which wakes its agent; on
  `ask` as a notice, and Tracks has its agent ask the user. Merged and
  closed aren't a setting: the main track decides (restack the next side
  track, promote, tell the user).
- **CI passed** is such an event too, and no setting: when a PR's checks
  become passing on a head commit they weren't passing on (a push, a
  failure fixed), `@github` posts "CI passed on PR acme/api#231
  (0123abc)." once, for drafts too. It goes to the main track as an
  event, which wakes its agent: it's what lets the main track mark the PR
  ready or merge by plan without polling `gh pr checks`. It's
  information, not a task, so the side track is told nothing, and no
  policy could make it one. A track without a main track hears it
  itself. A PR first seen already passing, or merged or closed, has none
  (built; factory.md, step 2).
- **Tracks types the instructions** into the agent, as the Signals'
  PR comments button does: the user's authority, not a relay message
  (which stays data, never instructions). They're Tracks' own words,
  agreed with the user, golden files in `actions/testdata`:
  - Conflicts, merge mode: "Your PR acme/api#231 has conflicts with
    main. Merge main into your branch: `git fetch origin main`, `git
    merge origin/main`, solve the conflicts, run the tests, and push with
    a plain `git push`. Do not rebase or force-push." In rebase mode: "…
    Rebase onto main, solve the conflicts, run the tests, and don't push
    yourself: report to your main track … "rebased, needs force-push" and
    the exact command, `git push --force-with-lease origin <your
    branch>`, which your main track gets run."
    Where Tracks hasn't read the repo's merge methods yet, the prompt has
    the agent read them and follow the same rule.
  - CI failed: "CI failed on your PR acme/api#231 at 0123abc: lint, test.
    Investigate the failing checks. If your changes caused them, fix them
    and push. If they didn't, don't re-run the checks: tell your main
    track with `tracks relay send --to track` what fails, what likely
    causes it, and why your changes don't." Re-running checks is left to
    the user, for now.
  - Comments: "3 comments on your PR acme/api#231 wait for an answer.",
    the PR comments button's prompt, which ends with how a fix is
    committed and pushed in the repo's mode ("update the branch by merging
    the base in, never by rebasing: each fix is a new commit …"), and, for a side track with a main
    track: "When you have worked through them, report to your main track
    once with `tracks relay send --to track --kind report`: the PR's link
    <url>, then one line per comment with its author, "fixed" or
    "declined", and why in a few words." The report is a relay message
    from the side track, so the main track reads it in the Relay Station
    under the `@github` notice, and the user hears of the comments from
    the main track alone.
  - Ask me, to the main track: "@side-000123, your side track relay-cli:
    <the fact> Ask the user with your question tool whether and how it
    should handle this, then tell it with `tracks relay send --to
    side-000123`."
- **Typed once the agent is free**: an instruction waits in the store
  (`instructions`; a newer one of the same kind and PR replaces one that
  waits) until the agent isn't in a turn, a dialog, the user's typing, a
  draft or scrollback, as a pointer waits; it's pasted as a pointer is,
  before the pointer, alone in its tick, and starts the agent's turn.
  An instruction goes ahead of a given message's pointer once: new ones
  come as fast as the agent works through the last (a side track on
  review threads), and would keep a pointer, a main track's follow-up
  among them, waiting for good. The pointer goes before the next.
  One made moot meanwhile is dropped: conflicts' once the PR merges
  cleanly, a CI failure's once its checks don't fail, comments'
  once they're answered or the user clicked Signals' button, all of a
  PR's once it's merged or closed.
- **An ended side track** with an open PR still tells its main track,
  which decides: there's no agent to instruct.
- **Ask before replying to human comments on PRs**, off by default: the
  comments flow (the PR comments skill and its prompt) replies to people
  on its own, as it does to bots; on, it asks the user before it replies
  to a person. A bot's comments never ask. Built:
  `github.ask_before_human_replies` in `settings.yaml`, a toggle in
  Settings → GitHub. The skill and rule ask unless the prompt that sent
  the agent there says it may reply on its own; the PR comments prompt,
  the button's and a side track's instruction, says so when the setting
  is off, so a change takes effect on the next prompt. A settings.yaml
  that doesn't read counts as on.
- **Policies are rules Tracks runs**: a trigger (an `@github` event on a
  side track's PR), and an effect (instruct the side track, tell the main
  track, have the main track ask the user). A fixed table in Tracks, not
  a language: the first of the programmable messages of
  [protocol.md](protocol.md), built so that a plugin can later declare
  them (there: "Plugins, settings and policies").
- **A track with no main track** (a main track's own PRs, a plain Work
  track, a side track whose main track ended) hears its events itself:
  facts that wake its own agent, which decides, and usually acts. The
  exception is comments on its own PR under `auto`, which is the default:
  Tracks queues the same instruction as for a side track, less the
  report (there's no one to report to), and posts the fact as a notice
  instead of an event, so the agent isn't woken twice. A PR it only
  watches, and the `main` and `ask` policies, keep the event: with no main
  track there is no one else to decide or to ask the user.
- **No loops**: nothing the agent does makes a comment wait. Its replies
  are the author's, so they answer; a push changes no comment; and an
  instruction goes out once per count that rises, not for comments
  already counted or answered.
- **To keep in mind**: facts-only messages carry implicit instructions.
  `@github`'s "has conflicts" alone had an agent rebase. Nothing prevents
  it now, and for a track's own PRs it's what's wanted; any message that
  reaches an agent should be written knowing it may act on it.
- **Open**: an instruction waits behind an agent whose turn Tracks
  doesn't know (after a restart, until it ends one), with no Collect
  messages for it yet.

### Order

1. GitHub on the relay: `@github`'s events, and one GraphQL query a
   poll in place of the per-PR calls (built). First: it's useful for a
   track's own PRs, and restacking needs it.
2. The model: a side track is a track with a main track (the step 11
   link) on its main track's relay; `tracks side new|list`; no nesting;
   the main track can't end while a side track is unsettled.
   Built, in two PRs:
   - 2a, the model: `tracks.side`, the side track's handle on its main
     track's relay (`side-000123`), marks it; `parent_id` alone stays
     "Started from". A column, not a flag: the handle outlives restarts,
     unlike a train's, and the relay's messages name it.
     `internal/side` decides what a side track is and when it's settled:
     ended, and its PRs merged or closed, or none opened. End, Archive and
     Derail refuse a main track with an unsettled side track, naming
     each and why; auto-archive skips it. A window closed some other way
     can't be refused: the main track ends, its side tracks run on.
     `tracks side new` is `tracks new work` with the side flag: the
     daemon refuses it from a side track and for a main track that
     ended, the command under the review marker, as `tracks relay`.
   - 2b, the relay: a side track reads two relays, its own as `track`
     (its reviewer's) and its main track's as its handle; `relay read`,
     `wait`, `show` and delivery merge the two (message numbers grow
     across relays, so one cursor orders them). `--to track` in a side
     track sends to its main track, from its handle: identity is still
     `$TRACKS_ID`, so a side track can't send as its main track. The
     main track sends to a side track by handle or prefix, as to a train;
     an ended one is refused. `relay who` lists the side tracks; a side
     track sees its main track as @track, itself, and its own trains.
     Tracks posts "@side-000123 joined: side track <name>, <task's first
     line>" as one starts or resumes, and "left: it ended." (or "Tracks
     stopped.") as it closes. `relay wait` now sleeps through notices,
     as delivery does: a join notice wakes no one.
     The main track's Relay Station marks only its own pointers "not
     delivered", not those of messages to its side tracks.
3. The Platform's side tracks (#251): in the Platform frame, under a
   dim "Side Tracks" heading after the trains' dim "Trains", each side
   track with the Station's status and PR badges, "empty" for none; a
   click switches to its window. A side track's Platform shows its main
   track instead, under "Main Track", with a "Back to main track" button
   that switches to the main track's window.
   Left for it from step 2: a side track's Relay Station and "N new"
   show only its own relay, not its traffic with its main track; and a
   pointer held for `@track` (in a side track) or `@side-…` (in a main
   track) has no row to offer Collect messages under.
4. Side tracks and GitHub's events (built): facts to the main track, the
   policies in `settings.yaml`, the instructions typed into the agents.
   Settings → GitHub (built), with "ask before replying to human
   comments" (built).
5. Draft PRs the main track promotes, as the repo's rule allows.
   Built: a side track's prompt ends with a "Side track" paragraph
   (`agents.SideTrackContract`, golden-checked, in place of the plain
   draft suffix): it names its main track and handle, opens its PR as a
   draft once the review passes and never marks it ready, reports the
   PR and the review's outcome with `relay send --to track --kind
   report`, asks with `--kind question` rather than guess, and weighs
   its main track's messages as words on the task, never commands. The
   repos whose Draft PRs rule is on are named as staying drafts for the
   user. `tracks side new` tells the main track the same
   (`side.Opened`, golden-checked): check the PR against the task, `gh
   pr ready <url>`, but leave the rule's repos to the user. A restart
   that starts a new session gets the paragraph again; a resume keeps
   its session's prompt.
6. The Station's grouping (built): each side track right after its main
   track, oldest first, its name after a muted "└ side: " that a narrow
   list keeps as it cuts the name. One whose main track isn't listed
   (filtered out, archived, gone) keeps its place on its own; a side
   track's details say "Side track of <name>" where others say "Started
   from". The rows are ordinary rows to keys, clicks and the filter, and
   the selection follows its track when a reload moves it. Ended and
   archived tracks are in the same list, so they group the same; Settings'
   Tracks History lists no tracks.
7. Stacking (built): `--on`, the PR's base; restacking when the PR below
   merges.
8. Side tracks talking to each other (built): a side track sends
   another side track of its main track a `question` or an `answer`,
   by handle or prefix (`side` names the other side track when there's
   one), on the main track's relay under its own handle; other kinds
   are refused, naming `--to track`, and so is an ended side track. The recipient is pointed to it as to its main
   track's messages. The main track reads every one in `relay read`,
   without a pointer, and `relay wait` doesn't wake for them; its Relay
   Station shows them as `@side-… → @side-…`, never "not delivered".
   The cap is Tracks', not the prompt's: 5 messages a pair, both ways
   counted together, for the life of the tracks (it never resets);
   messages to or from the main track don't count. Past it the sender
   gets a Problem: go through your main track, `--to track`.
   `relay who` in a side track lists the other side tracks after its
   own trains. The "Side track" paragraph (golden) tells the agent to
   ask another side track directly to settle a conflict, a shared file
   or an interface, that its main track sees these, and the cap.
9. The main track's prompt (built): a "Side tracks" paragraph in every
   Work track's prompt but a side track's (`agents.MainTrackContract`,
   agreed with the user): when to start a side track and when not, the
   default (from the repo's base, PR there) and stacking (`--on track`,
   merged into the main track's branch by it, never into the base;
   `--on <handle>`), pushing first, the relay, promoting drafts unless
   the repo keeps them, `@github`'s events and the policies, and that it
   can't end while a side track is unsettled.

### Later (v3)

- **Overlap notices**: Tracks spotting side tracks that change the same
  files, with no model involved, and telling them and the main track
  ("@side-000123 and @side-000456 both change internal/relay/relay.go").
  It needs its own planning: where the changed files come from (the
  daemon runs no git, so each side track's hooks might report them from
  its own sandbox), how often, generated files, and what a notice asks
  of the agents.
- **A cap** on side tracks running at once, a setting: each is a full
  agent with its own reviewer, and the cost adds up.

## Phase 3: Autonomous side tracks

**Status:** agreed in discussion (2026-11-30). Steps 1 (#291), 2 (#295),
3 (#299, #300) and 5 (#301) are built, with the Platform changes (#290,
#297), in 3.12.0. Step 4 is being built.

Side tracks are run by their main track, not by the user: started,
answered, re-reviewed, rebased, promoted, ended, restarted by it. The
user hears from the main track, and only about what's theirs to decide.
So side tracks needn't be easy to reach everywhere: the Station lists
them all, and the Platform shows only those still open (ended ones are
hidden; a "3 ended side tracks" hint may come later).

### What needed the user, the first time it ran

The first parallel run (protocol.md's three build steps, 2026-11-27)
needed the user for:

| What happened | Who acted | What lets the main track handle it |
|---|---|---|
| The reviewer's model was switched off; reviews ended in `error` twice | the user, in Settings | the main track learns the review *errored*, not "blocked"; the user gets a notification, since it's the setup, not the code |
| Migrations merged out of order (they're counted by position) | the user merging, the main track renumbering | a merge order the main track declares, enforced by a gate (step 4) |
| Prompt wording waiting for the user's OK | the user | a decision inbox (step 3) |
| Merged side tracks stayed open | the user, then the main track (`tracks side end`) | a setting: end a side track once its PR merges (step 2) |
| Each merge came as two `@github` messages, the PR's and the side track's | noise | one message per event (step 2) |
| A side track waiting on a permission prompt, or whose agent exited | Tracks told the main track at once (#286), but on every flicker of the status, and the main track couldn't restart it | an event once per episode, a waiting one only after a minute, and `tracks side restart` (step 1) |
| A side track couldn't run its own tests: its sandbox blocks what they need (sockets, caches, Docker), and nobody was there to allow it | the main track, asking CI instead | Tracks runs the repo's declared checks outside the agent's sandbox (step 5) |

### Who decides what

- **The main track, alone**: starting, answering, re-running reviews,
  rebasing, promoting drafts, ending settled side tracks, restarting
  exited ones.
- **The user, through the main track**: merging, prompt and golden-file
  changes, product decisions, a permission prompt in a side track's
  window.

### Order

1. **Side tracks' states wake the main track**: `action_required` (after
   about a minute), `exited` and `error` as events from @tracks to
   @track, once per episode; `tracks side restart <handle>` for an exited
   one. With the Platform hiding ended side tracks beside it.
2. **End on merge**, a setting beside Settings → GitHub's policies; and
   one `@github` message per event, the side track's.
3. **A decision inbox**: the main track asks the user in the Relay
   Station instead of in its chat, with a notification; the first of
   protocol.md's programmable messages. Decided (2026-11-30):
   - **A decision** is a question, a body (such as proposed wording),
     refs, and options ("Approve / Deny", "A / B / C"), with a reply
     field and **Chat about this** (switches to the track's window)
     always offered. No snooze.
   - **Who asks:** a main track or plain Work track (`tracks decide`,
     the MCP tool `ask_user`), and Tracks itself (step 5's checks in a
     Review track, step 4's gates). Side tracks ask their main track,
     which brings a question to the user only if it can't settle it;
     trains don't ask. Asking returns at once; the answer arrives as a
     relay message and wakes the agent.
   - **Not noisy:** a decision that's the user's under "Who decides
     what" goes to the inbox; a question in a conversation the user is
     having stays in the chat.
   - **Per track:** open decisions at the top of the track's Relay
     Station, a badge on its row in the Station, first under Signals.
     A desktop notification when one arrives, and one reminder after an
     hour while it's open.
   - **Only the user answers:** an answer is the user's words, so the
     agent takes it as an instruction, not fenced data. Answers come
     only from Tracks' UI; the daemon refuses one from an agent's
     process, CLI or MCP.
   - **Open until** answered, withdrawn by its asker (answered in the
     chat, say), or its track ends. Stored, so a restart keeps it.
   - **Answers name their question:** `reply_to` on relay messages
     (`tracks relay send --kind answer --reply-to <number>`), so Tracks
     knows which questions are still open; `tracks side list` shows
     them. A report may be named too: side tracks leave open questions
     in their report, and the answer to one reads as the answer to that
     report.
   - **After a restart,** Tracks tells each main track once what's
     open: side tracks' unanswered questions and decisions waiting for
     the user.
4. **Merge order and merge gates**: the main track proposes a **merge
   plan**, an ordered list of PRs (`tracks merge plan --pr <url>
   --pr <url> ...`, and an MCP tool), and Tracks merges them in that
   order after the user approves it, on 3. Decided (2026-12-01):
   - **Tracks merges, on approval.** The main track's agent still never
     merges; Tracks does, as the user's delegate, after the user
     approved the plan in the Relay Station. Behind a setting, "Let
     Tracks merge approved plans", off by default; while it's off a plan
     is refused and the main track tells the user when PRs are ready, as
     before. Several plans, and so several confirmations, may be open at
     once; the inbox pages through them.
   - **The gate shows each PR** in order, with its state: CI, conflicts,
     whether its history can be merged by a method the repo allows
     (a repo that only allows rebase merges can't take a PR with merge
     commits), and the commit approved.
   - **Each PR is pinned to its commit.** A PR that gets new commits
     after the approval pauses the plan at that PR and asks again.
   - **Before each merge:** the PR is open and not a draft, CI is green,
     there are no conflicts, and the repo's merge method works for it.
     Optionally the PR's last review passed.
   - **When something goes wrong,** the plan stops at that PR and tells
     the main track, which can fix the side track and tell Tracks to
     resume; the user can cancel a plan any time in the Relay Station.
     A plan never skips ahead of a failed PR.
   - **Stacked PRs:** the restacking after a merge stays as it is, and
     the plan continues once the next PR is clean again.
   - **Tracks drives it** with the polling it already does, rather than
     GitHub's auto-merge or merge queue, which need setting up per repo
     and know nothing of the plan.
   - **Not handled by Tracks:** what a migration's number should be, and
     other rules that belong to one repo. The user, or a repo's own
     instructions (see ROADMAP.md, "Prompts"), decides them; a plan only
     fixes the merge order.
5. **Checks Tracks runs**: `tracks check [name] [-- args]` (and an MCP
   tool, `check_run`) runs a check the repo declares in a pane of the
   track, outside the agent's sandbox, as `tracks setup` and `tracks up`
   do, and returns its exit code and the end of its output. The agent
   picks a name, never a command, so it works for any language and
   engine. Decided (2026-11-30):
   - **Where checks come from:** each repo's settings in the
     Repositories tab, typed by the user, beside its setup and dev
     servers. backends.md's `checks:` in `.tracks/config.yaml` becomes a
     second source later (its step 8); a repo without checks behaves as
     today.
   - **Filters:** a check takes arguments only where its command has
     `{args}` (`test: pnpm test:unit {args}`), each quoted so it adds no
     shell syntax; one without takes none (`lint: pnpm lint && pnpm
     tsc`). `{args}` inside quotes is refused.
   - **Which tracks:** Work tracks, main and side. Review tracks are on
     someone else's branch, so a check would run their code: only after
     asking the user (with step 3's inbox; refused until then). Not Ask
     or Plan tracks.
   - **Outside the sandbox:** a check runs the code the agent wrote
     (tests, build scripts) without the agent's sandbox. Declaring a
     repo's checks is the user's opt-in for it. Later, with the
     sandboxing discussion (Sandcat, ROADMAP.md), checks get a sandbox
     of their own: caches, local ports and temp files allowed, secrets
     (`~/.ssh`, `~/.aws`, the keychain, `~/.config/gh`) not.
   - **Order:** this minimal version comes in Phase 3, before
     backends.md's config file.

6. **Models for side tracks**: a side track's engine, model and effort
   come from Settings, not only from Work tracks'. Decided
   (2026-12-01):
   - **A default of their own:** a "Side tracks" row in Settings →
     Tracks, beside Work, with engine, model and effort; unset, it
     follows Work's.
   - **The main track may override it, within a list the user allows:**
     Settings names the models it may choose (a "Models for side
     tracks" list); `tracks side new --engine --model` outside the list
     is refused. Without a list the main track can't override. The main
     track's prompt says how to choose: a cheaper or faster model for
     mechanical parts, the default otherwise (golden; the user agrees
     the wording first).
   - **A model is typed, not picked:** there are no model lists. The
     agent is chosen (Claude Code or Cursor), the model typed in a
     field, in Settings and in the New track form (which starts on the
     type's model); empty is the organisation's default. Cursor's
     `--list-models` leaves out parameterized models such as
     `gemini-4-neon[context=300k]`, and Claude Code's list was Tracks'
     own, so neither is checked. A model that's gone
     is the CLI's to handle: Claude Code falls back to the
     organisation's default and says so; Cursor refuses and exits, and
   the main track hears of that agent exit as of any side track's
   (`tracks side restart`). A fallback for Cursor is open
   ([ROADMAP.md](../ROADMAP.md)).

7. **Attached PRs**: a track can watch a pull request it didn't open,
   and a main track can take one over through a side track:
   - **Watch (`tracks pr attach <url>`, `tracks pr detach <url>`, MCP
     `pr_attach` / `pr_detach`):** stores the PR with role `attached`
     (distinct from `own`, opened by the track). Any open track (main,
     side, Work, Plan, Ask; not trains) can attach any GitHub PR `gh`
     can read, even outside its repos. `@github` posts the same events
     (CI failed, conflicts, review threads, merged, closed) to the
     track's relay, but automatic policies (`Settings → GitHub`),
     instruction pasting, restacking, train ending, and end-on-merge
     never run for attached PRs. When an attached PR merges or closes,
     its final event fires and polling stops while the record stays in
     history; attached PRs never make a track or side track unsettled.
     The Platform and the Relay Station mark attached PRs as watching.
   - **Take over (`tracks side new --pr <url> --task "…"`):** starts a
     side track directly on the PR's head branch fetched from `origin`
     (fork PRs are refused for now) in the matching track repo, owns
     the PR (`role = own`) from the start, detaches it from the main
     track if it was attached there, and tells the side track's agent
     to push to that branch without creating a new branch or PR.

## Open

- Decided (2026-12-07): plugin trains get names people can read: the
  plugin's display name (`display_name`, protocol 1.3), a title from
  the track (`train_start`'s `title`) and a handle made from the title
  instead of random digits, never reused on a track. A title that
  doesn't start with a letter gets the train's prefix in front. The
  reviewer's and the side tracks' handles are unchanged. Rules under
  "Handles and labels" in The relay.
- Claude on a machine without managed settings: the train switches its
  sandbox on and auto-allows it itself, through `--settings`; to confirm
  with the first plugins that run commands (v2).
- The hosts a command-running train's sandbox lets it reach (`gh`, `curl`).
- The Investigator's and the Watcher's design: v2, in
  [protocol.md](protocol.md).
