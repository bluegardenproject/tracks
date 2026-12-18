# What belongs where

## Station

In v3, Station is the tab listing Tracks. In v4, a **Station** is a
persistent workspace for related work. **Grand Central** is the overview
across Stations. A default Station makes organizing work optional.

A Station brings together:

- the repositories it works with;
- available plugins and workflows;
- shared knowledge and architectural decisions;
- agent instructions and conventions;
- automation policies;
- activity and execution history.

For example, a Station for Tracks v4 could hold an ongoing architecture
Track, a run rebuilding navigation and another proving terminal recovery.
Ending either run doesn't erase the decisions behind it. A repository
can belong to several Stations without duplicating its setup instructions.

**Open:** how a team groups work. One Ledger Station could support
cross-repository work, or several Stations could share plugin packages
and repository definitions while keeping configuration and permissions
separate. Don't assume one Station per repository or product.

## Work and execution

| Term | Meaning |
|---|---|
| Task | The objective, inputs and acceptance criteria. |
| Workflow | A reusable definition of responsibilities, stages, constraints and outputs. |
| Run | One execution of a workflow for a task, with its own progress and evidence. |
| Stage | A logical group of work, not an ordering rule. |
| Step | A reusable unit of work that can occur more than once, including in parallel. |
| Assignment | A task-specific objective with an owner, dependencies and acceptance criteria. |
| Attempt | One execution of a step, with its inputs, result and evidence. |
| Track | A working environment for an agent, with worktrees when needed. |
| Main Track | The Track accountable for strategy, delegation and the result. |
| Side Track | A Track carrying out delegated work, with its own workspace, branch and review when writing code. |
| Train | A specialist agent serving a Track, such as a reviewer or investigator. |
| Plugin | An installable package that can supply capabilities, extend workflows and depend on other plugins. |
| Session | A running or resumable interaction with a program. A client can leave without ending it. |

A Track can work alone. A Main Track is a role, not a prerequisite for
starting a conversation. A workflow is not a fixed roster of agents.
Replacing a failed Train changes the participant, not the assignment.
See [the execution model](WORKFLOWS.md#a-definition-a-plan-and-a-history)
and [plugin composition](PLUGINS.md).

## Communication and coordination

The **Relay** carries messages between participants. The **Relay Station**
lets a person see exchanges and answer decisions. **Run state** records
who owns each assignment, dependencies, outstanding questions, findings,
required checks and outputs. Reading a message doesn't complete a task.

For example, the mobile Side Track needs an error breakdown. It can ask
its own investigator. The finding and its evidence should be available
to the other participants who need them, without the Main Track forwarding
the transcript. If two owners disagree on the fix, the Main Track resolves
it or raises a decision. Only the user can supply a required user approval.

**Open:** which participants can contact each other directly, how to limit
unproductive loops, and how much of a local exchange to share. Sharing a
result must not grant access to a specialist's tools or raw data.

## Station Memory and project knowledge

| Where | What belongs there |
|---|---|
| Run state | Work in progress, blockers, decisions for this run and verification evidence. |
| Station Memory | Private working context, cross-repo findings, conventions and decisions useful beyond one run. |
| Project documentation | Knowledge the team can use without Tracks, in the repo's own format. |
| Repository configuration | How to set up, run and check that repo. |

**Proposed memory model:** distinguish enduring foundations, decisions
that can be superseded and findings that can go stale. Keep the source,
date and authority of each. Give an agent a short orientation and let it
retrieve relevant details. A conflicting finding should surface for review,
not overwrite a user-confirmed decision.

Publication is explicit. Turn a selected decision into an ordinary change
to the team's existing docs, for example an architecture decision record.
Read upstream edits back from Git. Don't require a Tracks memory file or
publish conversations by default.

**Proposed repo settings:** extend the [repo config design](../design/backends.md)
with a user-local file outside the checkout using the same schema as
`.tracks/config.yaml`. Choose one source per repo: shared file, local
file or manual settings. Show the source and differences before switching.
Keep personal secrets out of shared files. A change to executable config
needs renewed trust; a missing file must not silently select other commands.
