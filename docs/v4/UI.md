# Tracks Terminal design

**Design, updated 2026-12-18.** Open Tracks to see what needs your judgment.
Open a Track to talk to an agent. Open a workflow run to see what it
has delivered and what's left. A run with thirty agents should take up
one place in navigation.

These are design decisions for the [Terminal client](../../apps/terminal),
not a list of shipped features. The images are static mockups with
example data. Exact spacing, labels, shortcuts beyond the existing prefix
and Quick Access, and breakpoints are proposals.

## Grand Central

**Default landing screen, 128 columns × 38 rows.** Two decisions need
an answer. A review is ready to read and a test run is progressing on
its own. Only the decisions belong in **Needs attention**.

**Hide Fast Tracks for now.** The earlier mockup below and the current
preview still show it. Don't duplicate the workflow catalogue here.
Keep the logo and use the space for work and attention. A small set of
user-chosen favourites is a possible later use, not another work type.

![Grand Central with the Tracks logo, Fast Tracks, global navigation, two decisions, six active items and the footer](grand-central.png)

**Compact proposal, 80 × 24.** Keep the questions, their owners and the
actions. Hide the banner, drop the Latest column and combine the two
creation actions under New. The earlier mockup below hides navigation;
the current preview keeps it visible at this size.

![Compact Grand Central showing the same decisions and work, with Navigation and Quick Access in the footer](grand-central-compact.png)

Keep v3's [ASCII logo and five-row colour blend](../../internal/ui/tracksview/banner.go)
on Grand Central whenever it fits. Both mockups use the
[Default theme](../../internal/theme/themes/default.yaml): dark background,
cyan [rounded frames with titles in the border](../../internal/ui/widget/frame.go),
amber focus and compact, labelled buttons. Keep themes editable. Use
theme tokens and Charm v2; don't make a second palette for Terminal.
Pair colour with text or a symbol so status and focus remain legible.

## Switching between Tracks and runs

- **Global sidebar.** Grand Central, Decisions, collapsible Stations and
  Settings. Open a Station for its overview, history, repositories,
  knowledge, plugins and settings. A default Station makes setup optional.
- **One level of work.** Each active Track or workflow run gets a name
  and one overall status marker. Don't list Side Tracks, Trains, retries
  or terminals as siblings. Completed work moves to Station history.
- **Sidebar behaviour.** Keep navigation visible whenever both panes fit,
  including during conversations. Allow drag resizing and remember the
  width per client. Keep the collapse feature dormant for now, without
  arrows, shortcuts or a footer action.
- **Contextual navigation.** Reach participants from their Track or run.
  Back returns to the previous view and focus. Don't add tabs for open
  Tracks or runs.

## Quick Access

**Actions, not running work.** Click Quick Access or use `Ctrl+B Q`.
Search the current Station's available actions by title, description,
category or keyword. Don't list running Tracks, runs, sessions, Side
Tracks or Trains. Use Grand Central and the sidebar to switch work.
This replaces the earlier design; the preview still lists sessions.

```text
Quick Access                                      Search…
  General
    New Track
    New shell
  Workflows
    Ledger Live-App Feature                       Implementation
    Ledger Bug Investigation                      Investigation
    Review Pull Request                           Review
  System
    Settings
    Quit Terminal…
```

Show only [user-facing workflows](PLUGINS.md#from-installation-to-quick-access),
not every dependency. A contextual action such as ending the current
Track is different from a list of participants. Keep Quit Terminal in
Quick Access only; confirm with Cancel selected. Quitting leaves sessions
running.

## Settings

Open Settings from the sidebar. Keep [v3's horizontal tabs](../../internal/ui/tracksview/tabs.go)
inside this page so users can switch between configuration areas by
mouse or keyboard. For example:

```text
General   [ Repositories ]   Engines   Plugins   Proxy
```

Use Repositories to add and configure repos, and Engines to manage
agent CLIs. The settings tabs stay local to this page.

## Workflow steps

Use the same expandable structure for three different questions:

| View | What to show |
|---|---|
| Configure | Which stages, steps and plugin contributions are selected? Which gates are mandatory? Enable compatible [extensions](PLUGINS.md#extending-an-existing-workflow) without editing a file. |
| Live run | What's happening now? Expand a stage to see the actual assignments, owners, prerequisites, parallel work and decisions. |
| History | What happened on each attempt? Inspect revisions, evidence, retries, human interventions, elapsed time and cost where known. |

```text
Ledger Live-App Feature                         Running
  ✓ Requirements
  ✓ Planning
  ▾ Implementation                             2 of 5 complete
      ✓ API integration
      ▾ UI components                          UI Side Track
          ✓ Implement
          · Review 1                           3 findings
          ✓ Fix
          ● Review 2                           Running
      ✓ Analytics tracking
      ○ Connect UI to API                      Waiting for UI
      ○ Integration tests                      Waiting for connection
  ○ Verification
  ○ Delivery
  [ Conversation ]  [ Participants ]  [ Activity ]
```

The rows summarize [dependencies](WORKFLOWS.md), not a fixed checklist.
Only show assignments once planned. Expand a step to inspect the owner,
conversation, inputs, outputs and failures. Don't make a user read a
transcript to learn why a step is waiting. A full graph editor is deferred.

## Inside a Track or run

An **interactive Track** gives the conversation most of the screen.
Open **Platform** from the footer (proposed shortcut: `Ctrl+B P`)
to find the Track's Trains, reviewer,
Side Tracks, terminals, services, PRs, checks and Relay Station. Start
with an overlay. Dismissing it restores focus; selecting a participant
opens its session without losing the route back to the Main Track.

```text
╭─ Navigation ────────╮ ╭─ v4 Brain ───────────────────────────────────╮
│   Grand Central     │ │ Agent conversation                           │
│   Decisions     2   │ │    ╭─ Platform · v4 Brain ─────────────╮     │
│                     │ │    │ › Reviewer           Ready        │     │
│ ▾ Tracks            │ │    │   Tests              Terminal     │     │
│   Terminal UI       │ │    │   Dev server         Running      │     │
│ › v4 Brain          │ │    │   Pull requests      1 open       │     │
│                     │ │    │   Relay Station      2 decisions  │     │
│   Settings          │ │    ╰───────────────────────────────────╯     │
╰─────────────────────╯ ╰──────────────────────────────────────────────╯
```

A **workflow run** puts the objective, progress, decisions and outputs
first. Show assignments, owners and verification evidence before raw
activity. Let the user talk to the Main Track to change direction or
inspect a participant when a result needs investigation.

```text
Ledger › CSV export                                  Needs attention
Goal       Export account history for QA
Decision   Include pending transactions?                     [ Decide ]
Progress   Format agreed  →  Export in progress  →  QA handoff
Evidence   Parser tests passed · Integration check pending
Outputs    Sample CSV · Draft PR
           [ Talk to Main Track ]  [ Assignments ]  [ Activity ]
```

**Decisions** opens the unanswered questions across Stations. In the
Relay Station, show the question, relevant context and possible answers
without requiring anyone to read the message log. Opening a decision
doesn't answer it. Agent-to-agent questions stay in activity.

| Work status | What the user needs to know |
|---|---|
| Running | Work is progressing, including internal questions and automatic retries. |
| Needs attention | A person must make a decision or supply input. |
| Blocked | Progress has stopped and automatic recovery is exhausted. |
| Ready | A result is available for review or handoff. |
| Paused | Work was intentionally suspended. |

These are work states, not process states. A program exiting successfully
doesn't prove a deliverable is ready. Losing contact with Core doesn't
mean the user paused the work.

## Creating work

**New Track** starts a conversation. Planning, writing docs, asking
questions and implementing a change can happen in the same Track.
No Ask, Plan, Work or Review type picker and no promotion step.

```text
╭─ New Track ────────────────────────────────────╮
│ Station       Tracks                         ▾ │
│ Name          [ Generate from prompt         ] │
│ Repositories  [ + Add repository ]             │
│ Agent         Station default                ▾ │
│ Initial prompt                                 │
│ [                                            ] │
│ ▸ Advanced settings                            │
│                   [ Cancel ]  [ Create Track ] │
╰────────────────────────────────────────────────╯
```

Preselect the current Station or the default one. Repositories are
optional: start with none, attach one later or select several. The
proposed form also makes the name and prompt optional, inherits the
Station's agent and keeps branch and permission overrides in Advanced.

**Explicit workflow** is the normal path when the user already knows the
process. Select its title directly in Quick Access. Render the resolved
[inputs](PLUGINS.md#inputs-and-delivery) rather than a client-specific
form for every integration. For example:

```text
Ledger Live-App Feature
  Jira ticket *              [                              ]
  Figma design               [ Optional if linked in Jira   ]
  Additional instructions    [                              ]
  Pull request               ( ) None   (●) Draft   ( ) Ready
                              [ Cancel ]  [ Start workflow ]
```

Show where supplied values came from and any missing requirements before
starting a [run](CONCEPTS.md). Keep Fast Review simple as a possible
plugin workflow: paste a PR URL and start. Reviewing another PR is
distinct from requesting independent review of a Track's own changes.

## Controls and footer

Keep the **`Ctrl+B` prefix**. Give every essential action a visible
mouse path as well as a keyboard path. Click to navigate, focus a pane,
answer a decision or dismiss an overlay. Support scrolling, selection,
copy and paste. When an application captures mouse input, provide a way
to select text locally. The exact override and prefix pass-through
bindings still need testing with interactive agents.

Keep **four rows** at the bottom, in this order:

1. **Reserved.** Leave the top row empty.
2. **Orientation.** Breadcrumbs, current status and global attention.
3. **Actions.** Clickable, contextual buttons and shortcut hints. Show
   creation actions on Grand Central and Platform on a Track. Keep
   Quick Access reachable everywhere.
4. **System.** Tracks version, LAN and WAN IP, CPU and memory, as in
   [v3](../../internal/footer/system.go). Use the machine running Core,
   not a future remote client's machine. Omit unavailable readings.

## Panes and restoration

Start with a single pane. A second, resizable pane can show a shell,
service or another session alongside the conversation. Allow focusing
and maximising either pane. Closing a pane detaches the view; **Stop**
is a separate explicit action.

Terminals belonging to a Track are shared automatically with its agent,
even when hidden. A Side Track owns its own terminals. Trains and other
Tracks don't inherit access. A user and agent should be able to inspect
the same test output without typing over each other; input ownership is
still open. Use an external terminal for private work. Keep secrets
providers interchangeable, with 1Password the first candidate.

**Restore work independently of where the client opens.** After an
update or restart, reconnect to all surviving sessions, including
background work. Restore layout, sidebar preferences and open views.
Keep workflow progress and unanswered decisions in Core. Never replay a
prompt or start a replacement agent to reconstruct the display. Surface
missing supervisors and known exits honestly.

Grand Central remains the default even when work is restored. Returning
directly to the last Station or workspace is a proposed client preference.

## Implementation order

The [first Terminal milestone](ROADMAP.md#first-milestone-v400-alpha1)
uses the existing local session API. Prove input, focus, scrollback,
resize, reconnect and mouse navigation on a real session, including on a
narrow screen. The mockups illustrate the design; don't invent
Stations, decisions, workflow progress or host metrics from terminal text.

As Core gains those concepts, add their real views. Defer a right context
sidebar, expandable participant lists, elaborate split layouts and a
graphical client. Revisit the Platform overlay after using it in practice.
