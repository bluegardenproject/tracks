# v4 decision log

Decided on 2026-12-14. These are design constraints, not claims about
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
