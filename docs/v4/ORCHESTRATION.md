# Delegate from an interactive Track

The Main Track is the agent you started. It can plan work, ask a Train to
investigate a question and give a Side Track an independent change. Core
checks the plan and owns the launches. The agent decides what to delegate
and whether the result meets the brief.

## Try it

1. [Start the preview](README.md#local-development-install) and create a
   **new Track** in a disposable clone. Existing sessions from before this
   change don't have the team CLI environment.
2. Open **Platform** (`Ctrl+B`, then `p`). Choose **Enable delegation**
   and confirm. This allows this Main Track to launch paid agents for
   its lifetime. Leave it off to keep working alone.
3. Give Main a task and tell it to use `"$TRACKS_CORE" team --help`,
   plan via `team plan`, check progress with `team get` or `team wait`,
   and verify each report before accepting it. For example, ask for one
   Side Track to implement a small change and a Train to list edge cases.
   Ask Main to request a decision before integrating anything.
4. In Platform inspect participants, pending decisions, plan revisions
   and relay activity. Open a participant to see its actual terminal,
   including any provider trust or login prompts. Open Platform from a
   child to return to Main. Grand Central shows the Main Track, not a
   second row for each participant.

Enabling doesn't inject input into the terminal or change the provider's
permissions. The agents must use the CLI to coordinate. Core doesn't type
relay messages into an idle agent's input buffer.

## Agent contract

The following commands run **inside the Main agent's environment**, not
in the shell that launched Terminal. Writes take one JSON object on stdin
and return the current team. `get` returns `null` before opt-in.

```sh
"$TRACKS_CORE" team get
"$TRACKS_CORE" team plan <<'JSON'
{"version":0,"reason":"Separate implementation and test design","briefs":[
  {"id":"parser","role":"side","objective":"Reject empty input in the parser","criteria":"Commit the change and run parser tests"},
  {"id":"cases","role":"train","objective":"List ambiguous whitespace inputs","criteria":"Give examples and expected outcomes"},
  {"id":"compare","role":"train","objective":"Compare the reports","criteria":"List missing cases","needs":["parser","cases"]}
]}
JSON
```

- Main submits incremental plans against the last `version`. Replace a
  queued brief by reusing its ID. Running work stays put. For a new
  attempt use a new ID and redirect queued dependencies. Plan history
  retains the reasons. Cycles and stale edits fail as a unit.
- A Side Track gets a separate Git worktree and branch at Main's
  **committed HEAD at dispatch**. A Train starts in a private empty
  directory, with no checkout. Both get a JSON brief with the base and
  accepted dependency reports. Dependencies order work; they don't merge
  branches or copy uncommitted files. Main owns integration.
- Launches inherit Main's engine and model selection, including a provider
  default if no model was pinned. The preview allows **3 open children,
  8 assignment IDs in total and 16 plan revisions** per Main. These are
  launch limits, not spending caps. There is no price-based model routing.
- `plan`, `accept` and `release` start ready work within the limit.
  `dispatch` resumes eligible queued work explicitly. An exited or
  accepted participant still holds a slot until ended.

### Relay and decisions

```sh
echo '{"kind":"question","to":"cases","text":"Does a tab count?"}' | "$TRACKS_CORE" team send
"$TRACKS_CORE" team get --fingerprint
echo '{"kind":"decision","to":"user","text":"Treat tabs as empty?","options":["Yes","No"]}' | "$TRACKS_CORE" team send
```

Participants can address Main or another running participant. The recipient
answers a question with `kind: "answer"`, `to` set to the asker, `reply_to`
set to the question number and `text` set to the answer. Only Main can
request a decision. Select an option in Platform; the answer appears in
the relay and resolves that decision once. Pending decisions block
acceptance, not all independent work.

Use `team wait --since <fingerprint>` with the previous fingerprint to
observe changes between reads. Waits are bounded; a timeout is not a
failure of the assignment. If a write loses its reply, inspect `team get`
before acting. Neither startup nor a read launches work or replays input.

### Evidence and cleanup

An owner reports with `team report` and `{"text":"…evidence…"}`. Exit
alone is not a report. Core records a clean Side Track's commit, or the
Train's starting base. Main checks the evidence and calls `team accept`
with `{"assignment":"parser","revision":"<full commit>"}`. Core rejects
a dirty or changed Side Track. Acceptance refers to that snapshot; it
doesn't run checks, approve a PR or merge anything.

`team cancel` changes assignment state **without stopping the process**.
Use `team release` for accepted, cancelled or failed participants. Both
take `{"assignment":"parser"}`. The user can also end participants from
Platform. Save changes first: worktree cleanup protects ignored files and
keeps branches with commits. Move files out of a Train before ending it.
End all participants, cancel queued work and answer decisions before
ending Main. Ending Main removes the local plan and relay history.

## Scope and trust

The [local API](README.md#headless-core) trusts the OS user. All team
members can see the same plan, messages and evidence. The CLI uses
`TRACKS_CORE`, `TRACKS_TEAM_MAIN` and a private `TRACKS_TEAM_KEY`; children
also have `TRACKS_ASSIGNMENT`. Core stores a key verifier and derives the
sender for keyed calls. User actions use the trusted local socket. This
prevents accidental misrouting, **not** impersonation by arbitrary code
running as the same OS user. Use only trusted agents. Keep secrets out of
briefs, reports and messages: Core stores them locally and sends briefs to
the provider CLI.

This preview is separate from [static plugin runs](MANIFEST.md#compose-a-review-board).
It doesn't yet turn a plugin step into an interactive team, enforce
independent [quality gates](QUALITY.md), or automate delivery.

`go test -count=1 -run TestPreviewBinaries/orchestration ./apps` exercises
the built clients, PTYs, Git worktrees, relay and restart using local
provider fixtures, without an account or live model.
