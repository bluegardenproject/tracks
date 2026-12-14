# Software factory

**Status:** planning (2026-12-09). Step 1 of the order below is built;
nothing else here is decided yet, and the order is a proposal. Builds on
trains.md's Phase 3 (autonomous side tracks) and protocol.md's plugin
trains.

## Goal

The user discusses a task with a main track. From there the main track
runs it to the end: it splits the work, starts side tracks and trains,
answers their questions, gets their PRs reviewed and green, and comes
back with one of two things:

- a question only the user can answer (a product decision, a permission,
  a prompt change), in the Relay Station's decision inbox;
- "done": what was built, the PRs, ready to merge.

The user never has to look at a side track's or a train's pane. Merging
stays the user's (or a merge plan's they approved).

## What we have

| Piece | Where | What it does for the factory |
|---|---|---|
| Relay | trains.md | tracks, side tracks and trains talk; reports, questions, events |
| Side tracks | trains.md, Phase 2 | the main track starts writers in their own worktrees, each with a review and a PR |
| Side tracks' states as events | Phase 3 step 1 | a side track that waits, exits or errors wakes the main track; `tracks side restart` |
| GitHub's events | Phase 3 step 2, Settings → GitHub | merges, conflicts, failed and passing CI, and review threads reach the main track or the side track, by policy (passing CI always the main track) |
| Decision inbox | Phase 3 step 3 | the main track asks the user in the Relay Station, not in its chat |
| Merge plans | Phase 3 step 4 | an ordered list of PRs the user approves once; Tracks merges them |
| Checks Tracks runs | Phase 3 step 5 | a repo's tests run outside the agent's sandbox |
| Reviewer train | review.md | every side track's change is reviewed before its PR |
| Plugin trains | protocol.md | read-only specialists (logs, analytics, docs) any track can ask |

## What still needed the user (2026-12-07 to 12-09)

| What happened | Who acted | What would let the main track handle it |
|---|---|---|
| A plugin train stopped on Claude's trust question for its plugin folder, on every train | the user, in the train's pane | fixed: read rules instead of `--add-dir` (#355) |
| A plugin train sat on that question for 10 minutes and nobody heard of it | nobody | fixed: step 1, trains' states wake the main track, as side tracks' do |
| A side track's agent was marked exited by a test leaking into the real tmux; its relay pointers stopped | the user noticed, the main track restarted it | fixed (#350); step 1 also makes a stale state visible |
| Review comments on PRs waited for the user's OK to reply to people | the user | in progress: comments handled on their own, a report to the main track (Settings → GitHub, `review_threads: auto`) |
| The main track waited for CI with `gh pr checks --watch`, blocking its turn | the main track | step 2 (built): checks passing is an event too |
| A side track couldn't run a live check (a real agent CLI, a real browser) | the main track did it | step 4: the main track's checklist says which checks are its own |
| "Is it done?" was put together by hand from side tracks, PRs and CI | the main track | step 3: a task groups them and ends with one report |
| A side track's force-push (rebase, restack, review fixes) was refused by auto mode; the user ran three | the user | fixed where the repo allows squash or merge commits: branches are updated by merging the base in, so no force-push. In a repo that allows rebase merges alone the side track reports "rebased, needs force-push" to its main track; step 5 follows up (trains.md, "Branch updates") |
| Installing a plugin needs the user's terminal | the user | stays: approving code that runs as the user is theirs |

## Order (proposal)

1. **Trains' states wake the main track.** *Built.* A train (a plugin's,
   or the reviewer) that waits on a prompt or exits without a report
   sends @tracks → @track an event, once per episode, a waiting one
   after about a minute, as side tracks' states do (both through
   `episode/`). The track ends it and starts another, or asks the user
   when the prompt is theirs. A review that ran with no report is told
   by its report. Left for later: see the open items below.
2. **Checks passing is an event** (built). A PR whose checks pass on a
   head commit they weren't passing on (a push, or a failure fixed) tells
   its track: @github posts "CI passed on PR acme/api#231 (0123abc)." once
   per such change, so the main track marks the PR ready without polling.
   - Routed as merged and closed are, not by policy: a side track's goes
     to its main track as an event, which wakes it; a track without a
     main track hears it itself. It's information, not a task, so there's
     no setting in Settings → GitHub and nothing is typed into the side
     track.
   - Drafts too. Several checks count as passing only when Health says
     they all do. A PR first seen already passing, merged or closed has
     none.
   - With `review_threads: auto` this closes the PR loop: review,
     comments, CI, ready.
3. **Tasks.** The main track opens a task when the user hands one over:
   a title, the agreed description, and the side tracks, trains and PRs
   started for it. The Relay Station shows a task's state; when its last
   side track is settled (PR ready or merged, nothing waiting), the main
   track sends the user one report: what was built, the PRs, what was
   left out and why.
4. **The main track's checklist.** The prompt that makes a track a main
   track says how to run a task: split it into side tracks, give each a
   self-contained brief, check each PR against its brief, mark it ready,
   do the checks side tracks can't (a live run), and only then report.
   Golden prompt change: agreed with the user first.
   - The prompt wording for trains is deferred to that prompt bundle.
     Meanwhile tracks find trains live, never from a prompt (it would go
     stale when a plugin is added or removed): `train_kinds` /
     `tracks train kinds` list what can be started, and a hook adds a
     one-line hint, once per server and agent, when a track calls an MCP
     tool a plugin's train covers (`requires_mcp`).
5. **Fewer permission prompts.** Count the prompts side tracks still hit
   (tool, command, folder) and move the common, safe ones into what Tracks
   allows a side track by default or a repo declares. A prompt that's left
   reaches the user through the main track's decision inbox, never as a
   pane to find.
   - **Force-pushes: done for merge repos.** A side track merges its
     base in where the repo allows squash or merge commits and pushes
     plainly. Auto mode's classifier refuses an agent's force-push whatever
     allow rule or hook is set (tested), so in a repo that allows rebase
     merges alone the side track rebases and reports "rebased, needs
     force-push" with the command. **Follow-up:** Tracks itself pushes a
     side track's own branch with `git push --force-with-lease origin
     <branch>`, a Tracks tool run by the daemon, outside the agent, for
     those repos.

Each step is one PR, run as a side track of the main track.

## Open items from step 1

For step 5 (fewer permission prompts) to pick up:

- **Restart a train.** There's none: a train's token, prompt and
  settings are made as it starts, and its session isn't resumed, so the
  event says end it and start another. A restart would redo those.
- **An error status from the pane's exit code.** Tracks reads no exit
  code from a train's pane (tmux's `pane_dead_status`), so a plugin
  train that failed shows as `agent exited` and is told as that.
- **Only Claude's trust prompt is read as waiting** for plugin trains;
  other permission prompts on a train's screen aren't detected, so a
  train stuck on one looks active.

## Open questions

- ~~Can a side track start plugin trains itself?~~ **Yes** (decided). A
  side track's agent has `train_kinds` and `train_start` like any
  track's; its trains' reports arrive on the side track's own relay.
- Does the main track mark a PR ready on its own once its review passed
  and CI is green, or does it ask? Today it does it by hand.
- Should a task's report also arrive as a notification, or only in the
  Relay Station?
- How much does a task remember across the main track's context
  compactions: is its description in Tracks' database enough, or does it
  need a log of decisions?
