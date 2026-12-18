# v4 decision log

Decisions 001–007 date from 2026-12-14. These are design constraints, not claims about
the current implementation. The [architecture](ARCHITECTURE.md) and
[roadmap](ROADMAP.md) separate the proposed implementation from them.

## 001 — Build v4 beside v3 in one repository

v3 must remain usable to develop v4. Keep its install, data and releases
working while building Core and Terminal as separate applications in a
monorepo. This lets one change update both sides of the API and test them
together. It also means a v4 preview must never replace v3 through its
normal update path. Don't move the whole v3 tree just to start v4.

## 002 — Run headless, with Terminal as a permanent client

The first deliverables are a standalone Go Core and a Go terminal client.
Core owns the work, Terminal owns the view. Both a future desktop client
and a terminal user must be able to return to the same running agent.
Building separate backends for each client would split their histories.

Keep the current visual identity and keyboard-first experience. A future
graphical client adds presentation options, not an obligation to leave the
terminal. Remote operation shapes the API now; opening a network listener
is not part of the first milestone.

## 003 — Own execution independently of tmux

v3 benefits from tmux keeping processes alive outside the daemon. Preserve
that property without making a window the lifetime of a Track. A richer
tmux connection could improve events, but would still leave Tracks managing
work through a multiplexer built around windows and panes.

Tracks will own process supervision and session identity. Don't depend on
another agent application's server. Use replaceable low-level libraries
for pseudoterminals and emulation. We inherit responsibility for terminal
compatibility, reconnection and cleanup, so prove those before building
the workflow engine.

## 004 — Organize around durable Stations

Related work often has no parent/child relationship. Don't keep an agent
alive just to group it. A Station persists across Tracks and runs, with a
default for people who don't need grouping. Present work and decisions
before individual agents. Keep the simple interactive path.

## 005 — Combine workflow rules with agent judgment

The workflow sets the objective, constraints and handoff. The Main Track
chooses how to solve the problem. Core records progress and enforces
dependencies, checks and approvals. A fixed script can't anticipate every
investigation; a conversation alone can't reliably enforce a required check.

Plugins can supply complete workflows as well as specialists. Use the same
runtime for plugin and user definitions. A visual editor, nested workflows
and the definition format are not decided by this choice.

## 006 — Keep shared knowledge independent of Tracks

A colleague without Tracks must be able to read and change a published
decision. Keep Station Memory private by default and publish selectively
to ordinary project documentation. A repo may opt into a Tracks-specific
configuration file for executable setup and services. Support a local
file too, so adopting Tracks doesn't require changing a team's repository.

## 007 — Set acceptance criteria independently of the model

Pick the checks an assignment needs from its scope and risk. Changing
the implementing agent, model or budget doesn't change those checks.
Independent review is one gate; the orchestrator also needs current
evidence of behavior and integration. Require all mandatory gates to pass
before acceptance.

Apply the [quality contract](QUALITY.md) manually while building v4.
Measure cost and time through acceptance, including rework. A cheaper
first attempt may be more expensive overall, and even a passing contract
can miss a defect. Use downstream QA to improve future contracts.

## 008 — Compose plugins without carrying the v3 format forward (2026-12-18)

[Plugins v2](PLUGINS.md) can start fresh. A plugin can work independently
and supply capabilities, specialists or workflows to other plugins.
Extend an existing workflow at declared points instead of maintaining a
copy. Support calling a workflow from another workflow, resolving the
nesting question in 005. The format and runtime for extensions remain open.

Keep Tracks independent of Ledger, GitHub and individual AI providers.
A Station can configure a shared integration for its own use. Installing
one mustn't change an existing workflow or confer permission to use it.

## 009 — Launch by intent, navigate by work (2026-12-18)

Prefer explicit workflow selection; keep **New Track** for work without
a predefined process. A plain Track can discover Station capabilities
too. Don't require an automatic classifier to start either path.

[Quick Access](UI.md#quick-access) is for actions. Plugins supply workflow
titles and input descriptions, not client UI. Grand Central and the
sidebar show active work; inspect participants in context. This supersedes
the earlier proposal to search running sessions in Quick Access and to
duplicate launch shortcuts in Fast Tracks. Hide Fast Tracks for now.

## 010 — Separate reusable steps from the plan for one task (2026-12-18)

Refine 005: the definition controls how much planning the Main Track may
do. A static workflow can branch, repeat steps and run them in parallel
without granting authority to rewrite the process. An adaptive or dynamic
plan can change during execution within its constraints. A change of plan
isn't permission to lower the bar set in 007.

Show [steps](UI.md#workflow-steps) before, during and after execution.
Keep task-specific assignments and individual attempts distinct. Use the
[feature and investigation cases](WORKFLOWS.md) to test the design.

## 011 — Make PR intent explicit (2026-12-18)

Use [three delivery modes](PLUGINS.md#inputs-and-delivery), not a
create-PR checkbox: `none`, `draft` (default) and `ready`. A draft stays
a draft for the user to promote. Ready requires the applicable gates.
None of the three grants merge authority.
