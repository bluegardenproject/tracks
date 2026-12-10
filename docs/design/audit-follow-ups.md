# Audit follow-ups

Ongoing improvements remaining from the 2026-11 codebase audit, after the first three
hardening PRs merged:

- **#263** — Git & worktree security hardening
- **#266** — Process, review, proxy & MCP isolation hardening
- **#275** — Terminal text sanitization, width-truncation panics, clipboard paste, and live-reload UI state

Items below are grouped by theme and intended to be picked up incrementally as small
PRs or discussed before larger refactors.

---

## 1. Security & trust boundaries

- **Unauthenticated `daemon.sock` and spoofable `$TRACKS_ID` / `$TRACKS_REVIEW`**
  - *Where:* `internal/hooks/install.go`, `internal/rpc/server.go`, `internal/daemon/handlers.go`, `internal/cli/{review,relay,side,train,trainshow,hook,panes,terminal}.go`, `internal/tracks/document.go`.
  - *Issue:* Every sandboxed track and reviewer has access to `daemon.sock` with no caller identity or scope. A prompt-injected or read-only agent can unset `TRACKS_REVIEW`, forge `tracks hook --track <other>`, derail other tracks, inject prompts (`rpc.Action`, `RelaySend`), hijack proxies, shut down the daemon, or probe host paths via `tracks new doc --document <path>`.
  - *Direction:* Issue per-track / per-reviewer bearer tokens checked by the daemon with role-scoped RPC authorization, and route `panes`/`close`/`terminal` through the daemon.

- **Shared primary `.git/config` writable from sandbox** *(also noted in `ROADMAP.md`)*
  - *Issue:* A sandboxed agent can still write the primary repo's `.git/config`, so filter drivers (via a worktree's `.gitattributes`) run in `git status` and daemon fetches honour `core.sshCommand` / `remote.*.uploadpack`.
  - *Direction:* Narrow the agent's sandbox to the primary repo's `objects/`, `refs/`, `logs/`, and its own `worktrees/<name>`.

- **CLI flag injection via `-`-prefixed prompts and model IDs**
  - *Where:* `internal/agents/claude/claude.go`, `internal/agents/cursor/cursor.go`, `internal/ui/tracksview/engines.go`, `internal/cli/side.go`.
  - *Issue:* Positional prompt arguments are passed before flags without `--`, and model IDs aren't rejected when starting with `-`.
  - *Direction:* Place flags before `--` + positional prompt and reject `-`-prefixed model IDs.

- **Shell quoting and tmux format-string edge cases**
  - *Where:* `internal/hooks/install.go`, `internal/hooks/reply.go`, `internal/agents/cursor/reviewer.go`, `internal/agents/command.go`, `internal/shellx/shellx.go`, `internal/tmux/conf.go`, `internal/tmux/keys.go`, `internal/footer/footer.go`.
  - *Issue:* Unquoted `engine`/`id`/`run` in `/bin/sh -c`, missing `--` on `tee`, unquoted `${SHELL:-bash}`, `shellSpecial` omitting `#`/`\r`/`=`/`!`, and unescaped `$TERM` / XDG paths / `)` in `#(...)` tmux format strings.

- **Unvalidated PR URL scraping in hooks**
  - *Where:* `internal/hooks/prs.go`.
  - *Issue:* Unanchored `\d+` (`pull/123abc`), loose `strings.Contains(cmd, "gh pr create")`, and `TRACKS_PR_URL=` scraped from quoted text can attach unrelated PRs or block `side.Settled`.

- **Download, installer, and CLI file-read hardening**
  - *Where:* `internal/update/update.go`, `scripts/install.sh`, `scripts/uninstall.sh`, `internal/cli/newtrack.go`, `internal/cli/review.go`, `internal/cli/start.go`.
  - *Issue:* `update.go` has no `CheckRedirect` HTTPS-downgrade guard or `io.LimitReader` cap; `install.sh` doesn't pin the release asset host to `github.com/$REPO/releases/download/`; `uninstall.sh` `mv` breaks symlinked rc files and resets permissions to `0600`; `cli/newtrack.go` and `cli/review.go` do unbounded reads; `cli/start.go` creates `DataDir` with `0o755` before `store.Open` chmods `0o700`.

---

## 2. Prompts & review permissions *(changes golden files in `testdata`)*

These require explicit agreement first since they alter prompts/templates checked against `testdata/*.golden`:

- **Review track auto-approve & Cursor `--trust`**
  - *Where:* `internal/agents/cursor/cursor.go`, `internal/agents/claude/claude.go`, `internal/agents/cursor/reviewer.go`.
  - *Issue:* `track.Review` falls into `default:` alongside `Work` (running Cursor with `--force` and Claude with `--permission-mode auto`), and Cursor's reviewer passes `--trust --workspace <worktree>` unconditionally, auto-trusting a PR's `.cursor/rules/`, `.cursor/mcp.json`, and `.cursor/hooks.json`.
  - *Direction:* Disable `--force` / clamp Claude permission mode on `Review` tracks; stop passing unconditional `--trust` on the Cursor reviewer.

- **Reviewer `brief.md` fencing & `tracks-docs-reviewer` tool restrictions**
  - *Where:* `internal/review/review.go`, `internal/agents/claude/reviewers.go`, `internal/cli/review.go`.
  - *Issue:* `brief.md` is passed via `--append-system-prompt-file` with unfenced `p.Diffs` and `p.Brief`; `f.Path`/`p.Left` omit `oneLine()` while `-c core.quotePath=false` permits newlines in filenames; the untrusted-data warning is skipped when `p.PR == nil && p.Commits == ""`; `docsReviewerAgent` omits tool restrictions to keep MCP tools, inheriting `Edit`/`Write`/`NotebookEdit`/`Bash`/`WebFetch`/`WebSearch` with primary checkouts mounted via `--add-dir`.
  - *Direction:* Fence `p.Diffs`/`p.Brief`, always emit the untrusted-data disclaimer, sanitize paths/headers/URLs, and add `disallowedTools: Edit,Write,NotebookEdit` (and web tools unless enabled) to `docsReviewerAgent`.

- **Unescaped prompt interpolations & stale Cursor rule**
  - *Where:* `internal/agents/prompts.go`, `internal/agents/claude/prompts.go`, `internal/agents/cursor/prompts.go`, `internal/agents/cursor/rule.go`.
  - *Issue:* `s.Main` (which can be an untrusted PR title from Fast Review) and `t.Document` are interpolated without escaping; `cursor/rule.go` still states *"There are no dev-server commands (`tracks up`, `tracks down`...)"*, contradicting `DevServersContract`.

---

## 3. Reliability, concurrency & edge cases

- **Concurrent `settings.yaml` lost-update race**
  - *Where:* `internal/ui/tracksview/{engines,tracktypes,agentsettings,history,notifications,settings}.go`, `internal/cli/{engines,theme}.go`.
  - *Issue:* Each settings section does an unlocked read-modify-write (`Load` → mutate → `Save`), so editing two controls concurrently drops updates.
  - *Direction:* Serialize `settings.yaml` writes through a single locked `settings.Update` helper.

- **`PollPRs` stale `Open()` snapshot, FK abort, and GraphQL 100-item truncation**
  - *Where:* `internal/tracks/poll.go`, `internal/tracks/ghpoll.go`, `internal/tracks/reviewgithub.go`, `internal/tracks/github.go`, `internal/store/prs.go`.
  - *Issue:* Uses pre-poll `b.t.Open()` (missing `@github` events for tracks resumed mid-poll); aborts the whole poll loop on a single `SavePR` FK error if a track was derailed mid-poll; `reviewThreads(first: 100)` and `contexts(first: 100)` silently truncate large PRs; `parseThreads` ignores GraphQL `errors` and null nodes; `rollup` treats all-`CANCELLED`/`NEUTRAL`/`SKIPPED` checks as `ChecksPassing`; `store/prs.go` PR read-modify-write is non-transactional.
  - *Direction:* Refresh `OpenTracks` before the loop, skip deleted tracks on FK error, paginate `reviewThreads`/`contexts`, check GraphQL `errors`, handle `CANCELLED` explicitly, and wrap PR updates in a transaction.

- **`StartReview` / `WaitReview` race, orphaned `run` file, and global `reviewMu` stall**
  - *Where:* `internal/tracks/review.go`, `internal/tracks/reviewask.go`.
  - *Issue:* `WaitReview` stats `run` outside `reviewMu` and chooses `report.md` vs `answer.md` once before polling; `StartReview` writes `run` before `Session`/`Install`/`OpenReviewer` without rollback on error; holding global `reviewMu` across 30s `cursor.CreateChat` stalls 5s hook replies and other tracks; partial failure removing old `answer.*` in `AskReview` leaves `question.md` and wedges future asks.
  - *Direction:* Guard `os.Stat` under lock, write `handle` before `OpenReviewer` and `run` last with rollback, move to per-track locking without holding locks over external I/O, and fix `AskReview` file-removal order.

- **`review.Packet.OwnedBy` dead in production + `O(n²)` `SplitDiff`**
  - *Where:* `internal/review/packet.go`, `internal/cli/review.go`, `internal/tracks/review.go`.
  - *Issue:* `cli/review.go` calls `OwnedBy` before RPC when `p.PR == nil`; the daemon attaches `p.PR` later in `addPR` without re-filtering threads (and `OwnedBy` skips `p.Left`). `SplitDiff` concatenates line-by-line with `+=` before `Fit()` caps size.
  - *Direction:* Pass parsed CODEOWNERS rules to `addPR` (and filter `p.Left`), and use `strings.Builder` in `SplitDiff`.

- **`Promote` rollback after committed DB change**
  - *Where:* `internal/tracks/promote.go`.
  - *Issue:* If `Store.Promote` succeeds and `Store.Rename` fails, cleanup deletes worktrees and closes the window while SQLite already committed `kind='work'`.
  - *Direction:* Update `kind`, worktrees, and `name` in one SQLite transaction.

- **Daemon shutdown hangs & uncancellable watch loops**
  - *Where:* `internal/rpc/server.go`, `internal/daemon/setup.go`, `internal/ui/tracksview/watch.go`, `internal/ui/platform/platform.go`, `internal/ui/addtrack/create.go`, `internal/cli/{start,quickaccess,daemon}.go`.
  - *Issue:* `rpc/server.go` doesn't close idle connections or set read deadlines on shutdown (`calls.Wait()` can block indefinitely); `daemon/setup.go` omits `case <-c.stopping:`; UI watch loops use `context.Background()` with blocking channel sends; `cli` helpers ignore `cmd.Context()` across `time.Sleep`, and `stopDaemon` treats any ping error as daemon exit.

- **Side-track relay & handle edge cases**
  - *Where:* `internal/tracks/relaystation.go`, `internal/tracks/relay.go`, `internal/tracks/create.go`, `internal/relay/{format,relay}.go`, `internal/train/train.go`.
  - *Issue:* `RelayStation`/`RelayNew` query only a side track's own relay (hiding messages on `t.Parent`'s relay); `RelaySend` side→`@track` doesn't verify parent existence/openness; concurrent side-track creations can pick the same handle before `AddTrack`; `relay.Format` preview has no byte cap for long single lines; `CheckSend` omits `UserHandle`; `train.CheckHandle` permits reserved handles and trailing hyphens.

- **Other workflow & UI edge cases**
  - `internal/tracks/addrepo.go`: allows adding a repo to a `Cleaned()` (unarchived) Work track, breaking later `Resume`.
  - `internal/train/train.go` vs `tracks/review.go` / `cli/hook.go` / `cli/reviewstream.go`: substring vs line-start `REVIEW OUTCOME:` parsing mismatch on Markdown-formatted verdicts.
  - `internal/review/codeowners.go`: mid-segment `**` (`a**b`) converted to cross-directory `.*`; escaped `\[`/`\]` rejected.
  - `internal/agents/cursor/stream.go`: `system` event without `cwd` clears `s.cwd`; `relative()` corrupts path substrings; repeat suppression can duplicate segments or drop tokens; non-deterministic map iteration in `toolLine`.
  - `internal/agents/claude/transcript.go`: unchecked `scan.Err()` (16 MiB line limit silently returns stale turn), glob order instead of mtime, rejected `ExitPlanMode` still wins.
  - `internal/hooks/{input,screen}.go`: `claudeInputEmpty` resets `dim` per line; `cursorInputEmpty` can match a dim `→` hint below a real draft; `DialogOpen` matches text anywhere in pane output.
  - `internal/ui/tracksview/proxy.go` & `engines.go`: optimistic `"Removed port"` notice before RPC; 2s picker refresh resets against raw index; `setEngines` overwrites `e.checks` even when skipping `e.settings`; missing in-flight save guard in `repositories.go` and `themecreator`.
  - `internal/tracks/{comments,poll,github}.go`: unbounded `s.comments`/`s.threads` map growth, never-invalidated `s.repoNames` cache, unchecked `args[0], args[1]` in `github.go`, global `s.serverMu` held across 5s `Down` calls.
  - `internal/check/tail.go`: `termtext.Multiline(l)` turns `U+2028`/`U+2029` into `\n`, so a single element of the returned line slice can contain an embedded newline.

---

## 4. Architecture & maintainability *(to discuss and plan)*

- **Extract DTOs / contract types out of `internal/tracks`**
  - `internal/tracks` is a Layer 3 orchestrator, yet owns pure DTOs and errors (`Problem`, `ErrNoEngine`, `Failure`, `Request`, `Listed`, `Notice`, `Server`, `ProxyView`, `ReviewRequest`). As a result, `rpc`, `notifier`, and all `ui/*` packages transitively depend on SQLite, tmux, git, workspace, and concrete CLIs (`tracksview` also pulls `agents/claude` for `ShortModel` and sibling popups for key-help tables).
  - *Direction:* Move pure DTOs/`Problem` down into `internal/track` (or a leaf `internal/contract` aligned with `docs/design/protocol.md`), move `ShortModel` behind `internal/agents`, and pass key-help/bindings from `cli`.

- **Decompose `internal/tracks.Service`**
  - `tracks.Service` holds 43 fields, 6 mutexes (`mu`, `reviewMu`, `platformMu`, `setupMu`, `serverMu`, `reporting`) with undocumented lock ordering, a 39-method `Store` interface, an 18-method `Windows` interface, and ~9 subdomains on one receiver.
  - *Direction:* Split into focused components with narrow store interfaces and per-track locking (`github/prpoll`, `reviews/trains`, `relay/delivery`, `servers/setup/proxy`, `lifecycle`).

- **Decompose `internal/ui/tracksview` and trim files over ~400 lines**
  - `tracksview` has a 42-field `Model`, a 30-field `Config`, a 9-way `pickerFor` multiplexer across 3 tabs, and full Lip Gloss re-renders on every `MouseMotionMsg`. Several files exceed the ~400-line guideline (`tracksview/{model,details,agentsettings,engines,proxy}.go`, `agents/claude/reviewers.go`, `themecreator/model.go`, `addtrack/{model,view}.go`, `daemon/handlers.go`, `tracks/{tracks,review}.go`, `rpc/rpc.go`).
  - *Direction:* Extract `tracksview` tabs into child `tea.Model`s (matching `themecreator`), cache hit regions, and route UI repo writes (`cli/tracks_window.go`, `cli/quickaccess.go`) through the daemon so SQLite write ownership isn't split.

- **Unify duplicated infrastructure & test seams**
  - ~85% duplicated prompt composition across `agents/claude` and `agents/cursor`; `ReviewerInstructions()` lives in `agents/claude/reviewers.go` (~450L inline strings) even though Cursor uses it too; `hooks.Install` attaches all 11 hooks to Claude reviewers even though reviewers only handle `Stop`.
  - Repeated boilerplate: 10 identical `{ID string}` RPC param structs, 4 cancel-forwarding goroutines in `internal/daemon/`, 5 shell env-command builders, 5 UI `saving`/`pending` queues, 4 progress-channel pumps, 3 `watch()` reconnect loops, and 9 mutable package-level `var` test seams blocking `t.Parallel()`.
