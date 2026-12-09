# Agent protocol

**Status:** v2, planning. Plugins' shape, Tracks' MCP server and how
plugins reach the relay were decided on 2026-11-27 ("Decided"), and a
spike showed how Cursor gets Tracks' MCP server. The envelope and
programmable messages are still ideas. Built on the relay and the trains of
[trains.md](trains.md), and on its Phase 2, side tracks.

## Problem

- **The relay is a protocol nobody wrote down.** Handles, kinds, the star,
  fenced output, the pointer, `send|read|wait|who`: agents learn it from a
  paragraph in their prompt, and a new feature is another paragraph.
- **Agents are built in.** The reviewer is Tracks' own. Developers will
  want their own: a migration checker, a release note writer, a
  dependency watcher, a planner that comes with its team's context.
- **Messages only carry words.** "Rebase once #232 merges", "nobody edit
  relay.go while I do", "merge in this order once CI is green": today an
  agent writes them, another has to read, remember and act, and nothing
  holds anyone to them.
- **The user has to stay in the loop** however much the agents do among
  themselves.

## Not in scope, yet

- Agents across machines. The relay is local; so is this.
- **The conductor**: global watchers above the tracks, on a relay of
  their own (an `@station`), e.g. a dependency watcher over every
  track. An idea for later; v2's plugins live inside one track and its
  side tracks.
- Plugin kinds other than `train` and `track` (a theme, an engine, a
  policy).
- **A sandbox for plugins' code** (its MCP servers, context providers,
  event handlers): Tracks starts it as the user, outside the engines'
  permission prompts and sandboxes. Dropped for v2 (2026-11-27), to be
  discussed as a follow-up, with the sandbox for a command-running train
  (trains.md, "Open") and tools such as
  [Sandcat](https://sandcat.virtuslab.com/latest/index.html): a profile
  from the manifest (read the worktree, write the plugin's own folder,
  reach its declared `hosts`) on macOS and Linux.

## Decided (2026-11-27)

| | Decision |
|---|---|
| Where plugins live | First-party ones in a separate `tracks-plugins` repo, a folder each; later any git repo, holding one plugin or many |
| What a plugin is | A package of **components**, each with a `kind`: `train` (an agent a track starts) or `track` (a track type beside the built-in ones). One plugin may bring a track type and the trains it uses |
| Track types | Extend a built-in **base** only (`base: plan`): they inherit its worktrees, read-only mode and permissions, and add a brief, context, actions and the trains they suggest. No permissions of their own, for now |
| Code | Allowed, in slots the manifest declares, nowhere else (see "Code in plugins") |
| Trust | Nothing runs until the user approves: install pins a commit and shows the permissions, the hosts and the code's entry points; an update shows the diff and asks again when the code or the permissions changed. No sandbox for plugins' code in v2: like npm packages or editor extensions, it runs as the user once approved (see "Not in scope, yet") |
| The Reviewer | Stays built in; moves over last, as a plugin bundled in the binary, the strictest test of the interface |
| Managing them | A **Plugins** tab in the Tracks window, before Settings: add, update, remove, disable, and each plugin's settings (drawn from its manifest). The CLI does the same: `tracks plugin add/list/update/remove` |
| The relay | Plugins get the rights built-in agents have, no more: the star, the side tracks' rules (see "Plugins on the relay") |
| Who answers for what | Tracks keeps its **own** trains safe: the Reviewer and the built-in trains stay read-only and cut off from the user's MCP servers (`--strict-mcp-config`), so they can't post to Slack, comment on a PR or push. A **plugin** does what its author built and its user approved: a reviewer plugin that posts on GitHub or Slack is a valid plugin. Tracks shows a plugin's declared permissions on install and enforces its own tools' rules (the relay), but doesn't police what a plugin does with the user's MCP servers |
| Tracks' MCP server | Built **first**: every engine needs it, and it's how plugins' own MCP servers reach agents, as a gateway (see "Tracks as an MCP server") |
| Engines | Claude and Cursor both (Cursor through its plugin folder, see the spike); Copilot, Codex and others through the same server once they're engines |

## Plugins

A plugin is a folder with a `plugin.yaml`:

```yaml
protocol: 1.5                   # Tracks refuses another major, warns on a newer minor
name: acme-planning
display_name: Acme Planning     # optional, protocol 1.3
engines: [claude, cursor]       # for engine assets; omitted means both
settings:                       # drawn in the Plugins tab
  - name: adr_dir
    type: string
    default: docs/adr
    description: Where the plugin looks for ADRs.   # optional, protocol 1.2
components:
  - kind: track
    name: custom-planner
    base: plan
    brief: briefs/planner.md
    context: [ctx/adrs]         # context providers, below
    trains: [research]          # trains it suggests to its agent
    actions: [...]              # footer buttons
    defaults: { engine: claude, model: opus }
  - kind: train
    name: research
    lifecycle: one-shot         # or long-running
    permissions: read           # read | commands | write (write only as a side track)
    git: read                   # protocol 1.5: read | pr; read-only git (and gh), below
    hosts: ["*.atlassian.net"]
    brief: briefs/research.md
    mcp: [servers/jira]         # its own MCP servers, through the gateway
    requires_mcp:               # servers the user has set up, with their credentials
      - datadog
      - server: Mixpanel        # protocol 1.4: only these of its tools
        tools: [Run-Query, Get-Events]
    relay:
      sends: [report, event, question]
      reads: true
      subscribes: [github.ci_failed, train.done, relay.to_me]
```

A setting's `description` (protocol 1.2) is one line of plain text, up to
200 characters, shown under the setting in the Plugins tab. It is for the
user only; trains never see it. A manifest that uses it must say `protocol:
1.2` or later, because an older Tracks refuses fields it doesn't know. When
a manifest is written for a newer minor than this Tracks speaks and holds
a field it doesn't know, the error says the plugin needs a newer Tracks.

The plugin's `display_name` (protocol 1.3) is how people see the plugin
next to its trains: one line, up to 32 characters, any case and spaces
(`Acme Logs`). Without it, the plugin's `name`. It is not part of
what the user approves, so changing it asks for nothing again. A train's
label is `[<display name>] <title>`; see "Handles and labels" in
[trains.md](trains.md).

### Code in plugins

Code runs only in these slots, in any language, with a timeout per call,
its contract versioned by `protocol`:

| Slot | What the code does | Contract |
|---|---|---|
| MCP servers | Gives its agents tools of their own | Standard MCP, started by Tracks' gateway, never by the engine |
| Context providers | Runs when a track or train starts; its output goes into the prompt, fenced as data | JSON in (track, repos, task), text out |
| Event handlers | Runs on the events the component subscribes to, and decides | An envelope in; `deliver`, `notify`, `ask_user` or nothing out, within what the manifest declared. It never writes to the relay itself |
| Engine assets | Skills, subagents, commands, rules for its agents | Files Tracks installs per session, as it does the reviewer's subagents and Cursor's hooks plugin |

A long-running train such as the Watcher is a lifecycle Tracks runs: its
handlers wake on events or a timer, and an agent only when there's
something to think about.

`requires_mcp` names servers the plugin needs but doesn't ship: a
Datadog plugin uses the user's own Datadog server and credentials.
Tracks already lists each engine's servers (`agents.ListMCP`); the
Plugins tab says which are missing, for which engine.

An entry is the name `claude mcp list` prints, so it may be a claude.ai
connector's: `Mixpanel EU MCP (For Agent Intent & Platform)`. Letters,
digits, spaces and `. _ - ( ) &`, starting with a letter or digit, no
trailing space, at most 100 characters (nothing that could reach a shell
or a tool-name prefix unquoted). It matches a server of that name, or the
connector `claude.ai <name>`, ignoring case and runs of whitespace, since
Claude Code prints the same connector with different spacing. The full
name decides, so `Mixpanel` is the US connector and never the EU one; a
plugin that needs both lists both. The train's tool prefix follows Claude
Code's own: every other character becomes `_`, and a connector's runs of
`_` collapse to one with none at either end
(`mcp__claude_ai_Mixpanel_EU_MCP_For_Agent_Intent_Platform`).

An entry may also be `server:` and `tools:` (protocol 1.4), which limits
the train to those tools of the server, named as the server lists them
(`Run-Query`): explicit names, letters, digits, `_` and `-`, no wildcards,
listed once. Without `tools` a train may use all of the server's tools.
The tool list is part of what the user approves: it's shown on the
approval screen, and a changed list needs approving again (a lifted
limit or an added tool is reported as widening).

Tracks enforces it in the train's PreToolUse gate, the same one that
refuses every server the plugin doesn't require. A call to another tool
of the server is denied before it runs, with a reason saying the plugin
doesn't allow that tool and which it does, so a headless train never
prompts or hangs and the model moves on. The other tools **still appear
in the model's tool list but are refused**: Claude Code hides a tool only
by its exact name (`--disallowedTools mcp__<server>__<tool>`), a deny
rule on the server beats any allow rule, and a connector's tool list is
only known once it's connected, so Tracks can't build the list of tools
to hide. Checked with a real `claude -p` run against a throwaway MCP
server: the refused tool never reached it. Tracks doesn't check that a
listed tool exists: it can't know a connector's tools offline, so a
misspelt name is a tool the train can't call.

### Read-only git for a train (protocol 1.5)

A `permissions: read` train has Read, Grep and Glob and no shell, so it
can't see a diff, and it runs in its track's first repo, so a train
started from a track on another repo sees the wrong code. Protocol 1.5
gives it read-only git, and a pull request to look at.

**Manifest.** A train component may say `git:` (a track type may not, and
it needs `permissions: read`; a `commands` or `write` train has a shell
already):

| `git` | The train may run |
|---|---|
| (none) | no shell, as today |
| `read` | the read-only git commands below, on the files on disk and the repo's history, nothing else |
| `pr` | `read`, and GitHub's read commands for pull requests, through the user's own `gh` login |

`gh` is its own level because it leaves the machine and reads whatever the
user's login can, which the approval screen must say. `pr` includes `read`.
`tracks plugin check` refuses `git` on a track component, with another
permission, with another value, or in a manifest older than 1.5; the JSON
Schema gets the enum. The approval text says it: `git: read-only (log,
diff, show, …)`, or `git: read-only, and pull request reads through your
gh login`. It is part of the approval, ranked none < `read` < `pr`: a
raised level is reported as widening (`research: git pr, was read`). An
approval stored before 1.5 has none, and still matches.

**Enforcement.** The train gets Bash (`--tools` adds it, and it leaves
`--disallowedTools`), and a second `PreToolUse` hook, matcher `Bash`,
decides every call: `tracks hook --git-gate <file>`, the MCP gate's
sibling, reading a file of the train's folder (the level, the GitHub repos
it may name). Its reply is `allow` or `deny` with a reason that says what
to do instead, never a prompt, which would stall a hidden pane. A gate
that can't read its file or the call's input denies. The gate doesn't
trust the shell: it reads the command itself, and refuses what it can't
read exactly as the shell would.

- **Plain commands only.** At most 4 KB, one line, then words. A word is
  unquoted from `A-Za-z0-9 _ . / : @ % + = , ~ -` (`~` only after another
  character, and no word starts with `=`, even after an empty quote: zsh
  expands `''=gpg` to the path of gpg, and git would read it as a file
  outside the repo), or single-quoted (any
  character but `'` and control characters). Everything else is
  refused wherever it stands: `; & | < > ( ) { } $ ! # * ? [ ] "`, the
  backtick, the backslash, newline and control characters. So no compound command,
  pipe, redirect, substitution, expansion, glob, comment or here-document;
  `HEAD^` is written `'HEAD^'`. Why: a shell would run what the gate
  never read.
- **The first word is `git` or `gh`**, not a path, not `env`, not an
  assignment: no `GIT_*` in front. The second word is the subcommand: no
  `-c`, `-C`, `--git-dir`, `--work-tree`, `--exec-path`, `--paginate`
  before it, which is where `git -c core.pager=…` and `core.fsmonitor`
  run code.
- **Subcommands (`read`):** `diff diff-tree log show blame grep ls-files
  ls-tree cat-file rev-parse rev-list merge-base status`. Everything else
  is refused: fetch, pull, checkout, switch, reset, commit, push, config,
  branch, tag, stash, apply, am, rebase, clean, gc, worktree, submodule,
  remote, bisect, `archive` (writes a file), `difftool` and `mergetool`
  (run programs).
- **Flags are an exact list, per subcommand, never a blocklist**, because
  git accepts any unambiguous abbreviation of a long flag (`--ext` is
  `--ext-diff`, `--out` is `--output`): a flag not on the list is refused,
  so an abbreviation of a bad one is too. Attached values only
  (`--max-count=5`, `-U3`); a separate word is a revision or a path, and
  every word starting with `-` is checked. After a `--` words are paths.
  - Shared by diff, diff-tree, log, show: the flags that choose how a
    diff reads (`-p`, `--stat`, `--name-only`, `-w`, `-M`, `-U<n>`,
    `--word-diff`, `--color[=]`, …), plus `--no-ext-diff` and
    `--no-textconv`. Also diff: `--cached --staged --merge-base`. Also log,
    show, rev-list: how a commit reads and what log walks (`--oneline`,
    `--format=`, `-n<n>`, `--since=`, `--author=`, `--grep=`,
    `--first-parent`, `-S`, `-G`, `-L`, …). blame, grep, ls-files, ls-tree,
    cat-file, rev-parse, merge-base and status each have a short list of
    their own (the lists are in `internal/gitgate/git.go`).
  - A `--format=` or `--pretty=` value with `%G` is refused, with the
    modifiers a placeholder takes (`%+GG`, `%-GG`, `% GG`): the signature
    placeholders (`%GG`, `%G?`, `%GS`, `%GK`) run gpg on the commit's
    signature header, which a pull request chooses, and the program is the
    repo config's `gpg.program`. The environment sets those programs to
    `false` as well (below).
  - Refused on purpose, among what the lists leave out: `--ext-diff`,
    `--textconv`, `--filters` (run configured programs), `--output=` (writes
    a file), `-O` and `--open-files-in-pager` (a pager is a program),
    `--no-index`, `--contents`, `--ignore-revs-file`, `-f` of grep, `-x`,
    `-X`, `--exclude-from` (read files outside the repo), `--upload-pack`,
    `--receive-pack`, `--exec`, `--recurse-submodules`, `--batch*`,
    `--git-dir`, `--work-tree`, `--config*`. A path or revision word that
    is absolute or has `..` is refused too: git would read it as a file
    outside the repo (`git diff` of two paths is `--no-index`).
  - **diff drivers are switched off by the gate.** `diff.external` and
    `diff.<name>.textconv` run a program the repo's config names, and no
    environment variable can disable them. So for diff, diff-tree, log and
    show the gate adds `--no-ext-diff --no-textconv` after the subcommand,
    in the call's `updatedInput` (the hook's reply carries the whole input
    with the new command; a call that already has them is unchanged). This
    rests on Claude Code applying `updatedInput` of a PreToolUse hook: it
    is in the version this was built against (2.1.340, found in its
    binary; a live run of it is still to do). A test covers the gate's
    reply. If a Claude Code version stopped applying `updatedInput`, the
    original command would run, and `diff.external` would be the one
    driver the environment doesn't hold; the fallback is to refuse these
    four subcommands unless the call carries the two flags itself.
- **`gh` (`pr`)** only these, flags exact as above: `gh pr view <pr>
  [--comments] [--json <fields>]`, `gh pr diff <pr> [--name-only]
  [--patch]`, `gh pr checks <pr>`, `gh pr list [--state= --limit= --json
  --author= --base= --head= --label=]`, and `gh api <endpoint>` with GET only: no `-X`,
  `--method`, `-f`, `-F`, `--field`, `--raw-field`, `--input` (each makes it
  a write), `-H` (a header can change what a call does), `--hostname`; the
  endpoint is `repos/<owner>/<name>/<pulls|issues|commits|compare|check-runs|
  check-suites|statuses|contents|git>/…`, so no `graphql`, `user`,
  notifications or other part of the account; no `#` or `..` in it
  (a compare range, `main...feature`, is fine). `--jq`, `--paginate` and
  `--template` run in `gh` itself, on what it read, with two limits.
  gh's `--jq` reads the whole environment (`$ENV`, `env`), so a jq
  program naming `env` in any case is refused, and `gh` runs with a cleared
  environment (below). `--cache` is not allowed (it writes files). For `gh
  pr list`, `--search` is refused, and the values of `--state`, `--author`,
  `--base`, `--head`, `--label` and `--limit` take plain characters only
  (letters, digits, `. _ / @ -`): they go into GitHub's search query,
  where `repo:other/secret` would widen it past the repos above.
  `<pr>` is a number (the repo of the train's folder), a pull request URL
  or `-R <owner>/<name>`; the repos must be among those the train may name:
  the pull request's repo when the train was started with one, and the
  origins of its track's repos. `gh auth`, `gh pr checkout`, `gh pr
  comment`, `merge`, `review`, `close`, `edit`, `ready` and every other
  `gh` command are refused.
- **The pane's environment**: before `claude`, the train's command unsets
  every `GIT_*` it inherited and `GH_REPO`, and sets
  `GIT_CONFIG_GLOBAL=/dev/null`, `GIT_CONFIG_SYSTEM=/dev/null`,
  `GIT_CONFIG_NOSYSTEM=1`, `GIT_TERMINAL_PROMPT=0`, `GIT_OPTIONAL_LOCKS=0`,
  `GIT_NO_LAZY_FETCH=1` (a partial clone would fetch a missing object on
  `show` or `cat-file`, running ssh or a credential helper),
  `GIT_PAGER=cat`, `GIT_PAGER_IN_USE=1`, `GH_PROMPT_DISABLED=1`,
  `GH_PAGER=cat` and `GH_NO_UPDATE_NOTIFIER=1`, so a global diff driver,
  hook path or pager of the user's never runs on a pull request's files.
  The repo's own `.git/config` stays, which the user wrote and a train
  can't change (`config` is refused), and a pull request's files can
  name programs in it through `.gitattributes`. These are closed in the
  environment, where they beat the repo's config:
  - `GIT_ATTR_SOURCE=<the empty tree>` reads attributes from a tree with
    none, so a `.gitattributes` in the pull request can't select a
    `textconv` or a `filter` driver (clean and smudge run on `status`,
    `diff` and `blame`). It is from git 2.40: Tracks reads `git --version`
    when such a train starts and refuses an older one, since an older git
    would ignore the variable silently.
  - `GIT_CONFIG_COUNT=12` with `GIT_CONFIG_KEY_n` / `GIT_CONFIG_VALUE_n`:
    `core.fsmonitor=false` (a program git runs when it reads the index, so
    on `status` and `diff`), `core.hooksPath=/dev/null`, `core.pager=cat`,
    `core.attributesFile=/dev/null` and `core.excludesFile=/dev/null` (the
    user's own files, belt and braces), `log.showSignature=false` (runs
    gpg per commit), `gc.auto=0` and `maintenance.auto=false` (a read
    must not start a background run), and `gpg.program`,
    `gpg.openpgp.program`, `gpg.x509.program` and `gpg.ssh.program` set to
    `false` (a signature check runs the program the config names).
  - `diff.external` is the one key the environment can't turn off (an
    empty value is an error), which is why the gate adds the flags above.
  Tests run real git in a repo that configures each of these, and check
  that none of the programs run in the pane's environment, and that they
  do without it.
  - **`gh` runs through a wrapper.** With `git: pr`, the train's folder
    holds `bin/gh`, first on the pane's PATH (the gate only ever sees the
    word `gh`, never a path or an assignment, so the model can't pick
    another). It runs the real gh under `env -i`, keeping `PATH HOME USER
    LOGNAME TMPDIR LANG LC_ALL TERM`, the `XDG_*` folders, `GH_CONFIG_DIR`,
    the TLS and proxy variables and the git variables above, and nothing
    else: no token, no key, nothing a `$ENV` could print. `GH_TOKEN` and
    `GITHUB_TOKEN` are not kept, so gh must be logged in through its own
    config folder (`gh auth login`); a login that lives only in `GH_TOKEN`
    doesn't work for the train. A proxy address with a password in it is
    kept, so it can be read: don't. `GH_HOST` is not kept: github.com only.
    The PATH is not what the gate relies on, since a login shell's startup
    files can reorder it: the gate hands the call back with its first word,
    `gh`, replaced by the wrapper's absolute path (`updatedInput`, as for
    the git flags), so the wrapper runs whatever the PATH says. The
    PATH entry and the refusal of `env` in a jq program are the other
    layers.
  So `status` and `blame` stay on the list: with the above, nothing
  configured in the repo runs for them.
- A call with `dangerouslyDisableSandbox` set is refused. The MCP gate is
  unchanged.
- **`gh` runs outside Claude Code's sandbox (`pr` only).** With the sandbox
  on, `gh` can't read its login (`~/.config/gh`, which the sandbox denies
  reading) and may not reach api.github.com, so every `gh` call failed
  (`operation not permitted`) and `pr` was no better than `read`. The train's
  `--settings` therefore carries `sandbox.excludedCommands: ["<wrapper> *"]`,
  the wrapper's absolute path, as the gate writes it (quoted when it needs
  it). A `read` train and a train without `git` get no entry, and
  `allowUnsandboxedCommands` is never set, so `dangerouslyDisableSandbox`
  stays refused by the gate and nothing else leaves the sandbox. Why it is
  safe:
  - The entry matches the wrapper's path plus arguments, and only a call
    the gate rewrote has it as its first word: the gate allows no other
    command that starts with a path, so the model can't name the wrapper
    itself or any other program.
  - What runs outside is what `pr` already approves: the wrapper clears the
    environment, and the gate has limited the arguments to the reads above.
    The sandbox adds nothing the gate and the wrapper don't hold, except
    for a bug in `gh` itself.
  - Claude Code excludes a call only when every command in it matches an
    entry, so a chain (`;`, `&&`) that starts with the wrapper stays
    sandboxed. The gate refuses those anyway.
  - The exclusion needs no PATH: it matches the call as the gate rewrote it
    (`updatedInput`), not as the model wrote it.

  Checked live (Claude Code 2.1.340, `claude -p`, the train's generated
  settings plus `sandbox.enabled`, a public pull request): without the entry,
  `gh pr view 1 -R cli/cli` failed with `open ~/.config/gh/config.yml:
  operation not permitted`; with it, the same call returned the pull
  request. `cat ~/.config/gh/hosts.yml` is still refused by the gate (`cat
  is denied`), and without the gate the sandbox itself still refuses it
  (`Operation not permitted`), also when it follows the wrapper after `;` or
  `&&`. From Claude Code's documentation, not from a live run: an excluded
  call goes through the regular permission flow, and `excludedCommands`
  works with `allowUnsandboxedCommands` false. Not checked: whether the
  excluded call is also exempt from a network proxy allowlist of a
  user's (the live run used none).
- **What a read still writes.** `git diff`, `status` and the like may
  refresh the stat data in the checkout's own index (`GIT_OPTIONAL_LOCKS`
  doesn't stop it); that index is the train's worktree's, never the
  user's. Nothing else a command here does writes.

**Which code it sees.** `train_start` and `tracks train start` take an
optional pull request, `pr` (`--pr <url>`): a `github.com` pull request
link, as `tracks side new --pr` takes. With one, Tracks:

1. finds the repo on the Repositories tab whose origin is the link's
   `owner/name` (as a Review track does);
2. fetches `pull/<n>/head` and the PR's base branch (asked of GitHub, as a
   PR's title is), and adds a detached worktree at the head, in the train's
   own folder (`trains/<handle>/code/<repo>`), so the base is
   `origin/<base>` and `git diff origin/<base>...HEAD` is the pull
   request's change, whoever's it is: fork pull requests too, whose head
   lives on the base repo's origin;
3. does not run the train there (below): it runs in an empty folder,
   the same for every such train (`<hooks>/empty-cwd`), git
   is pointed at the worktree by the pane's environment (`GIT_DIR` its
   git directory, `GIT_WORK_TREE` the worktree, so a plain `git diff`
   reads it from any working directory, and `gh`, which asks git for the
   repo, finds the PR's repo through the same variables), and the
   train's settings let it Read the worktree by absolute path
   (`Read(//<worktree>/**)`, with the path it resolves to, as for the
   plugin's own folder). Its prompt says so: the link as data, the
   worktree's path, the base;
4. removes the worktree when the train ends, in the one place that removes
   its folder (End train, the track's end, a settled PR, a failed start):
   `git worktree remove --force` through the repo's primary checkout, then
   the folder. A crash leaves a stale entry, which `git worktree prune` in
   that repo clears the next time a train starts on it.

A train may take `pr` with any `git` level, `git` unset included: the code
on disk is its own. Without `pr` it runs where it does today (its track's
first repo). When the repo isn't on the Repositories tab, the train
doesn't start: `No repo on the Repositories tab has <owner>/<name> as its
origin: add it there first.` Tracks doesn't clone one, because that would
be a choice of where to put the user's code; and a train that thinks it
reviews a pull request it can't see is worse than none. The same when the
fetch fails (no access, no such PR), with git's reason.

**Why the train doesn't run in the checkout.** A pull request is someone
else's files. Claude Code loads, from its working directory, the
project's `.claude/settings.json` (hooks are arbitrary commands, `env`
can set `GIT_CONFIG_COUNT` or `GIT_EXTERNAL_DIFF` over the pane's
environment), `.mcp.json`, skills and `CLAUDE.md`, as soon as the folder's
trust question is answered, and a train has to be answered. So the
working directory is not the checkout, and what the pull request holds
is only ever read as data. It isn't the track's repo either: Tracks
copies `.env` files into a work track's worktrees, and Read of the working
directory needs no permission, so a prompt injection in a stranger's pull
request could have the train read one and quote it in its report. It is
one empty folder, `empty-cwd` in Tracks' hooks folder, created once and
read-only (a train without a pull request runs where it did before). It is
the same for every such train, not one per train, so Claude Code's trust
question for it is asked at most once ever, not on each train (a new
folder per train would stall every one in a hidden pane until the user
answered, which the plugin folders' read rules were made to avoid). Nothing
can write to it: a train has no Write or Edit, and the gate allows no
redirect, `tee`, or any program but the read-only git and gh commands; it
is also mode 0500, and a train doesn't start if it finds anything in it.
It is not the home folder, where Read needs no permission and holds the
user's files.
Plugin trains also start with `--setting-sources user`, so a repo's own
project and local settings don't load in any train; the hooks and the MCP
config of a train come through `--settings` and `--mcp-config`, which
that doesn't touch. (Claude Code applying the two as described is from its
documentation, not from a live run.) A symlink committed in a pull request is
not left to the read rule either (whether Claude Code checks a link's
target is not something to depend on): the worktree is made with
`core.symlinks=false`, so a link lands as a plain file holding its
target's text, and the pane's `core.symlinks=false` makes git read it
that way, so it isn't a change. Reading `leak -> ~/.ssh/id_rsa`
shows the text `/home/…/.ssh/id_rsa`, not the key. Making the worktree
runs nothing the repo's config names for a checkout either: the `git
worktree add` is given `core.hooksPath=/dev/null`, `core.fsmonitor=false`
and `--attr-source=<the empty tree>`, so the pull request's
`.gitattributes` can't pick a smudge filter. That is git 2.40 too, so a
train started with a pull request needs it whatever its `git` level is.

**Claude only**, as plugin trains are today: a train on another engine
doesn't start, `git` or not.

### Install, update, trust

- `tracks plugin add <git url>[@ref]`, or a local path while developing
  one; pinned to a commit.
- A repository that holds several plugins installs one from its
  subfolder: `tracks plugin add <git url>[@ref] --path <subfolder>`, or
  `https://github.com/<owner>/<repo>/tree/<ref>/<subfolder>` (the ref
  can't contain a `/` there; use `--path`). The plugin loads from
  `<subfolder>/plugin.yaml`; the subfolder is kept with the plugin, so
  `tracks plugin update` fetches the repository again and reloads the
  same one, and only changes inside it count. The subfolder must be a
  real folder inside the repository: `..`, absolute paths and symlinks
  that leave it or lead into it are refused. Plugins from different
  subfolders of one repository install side by side. The Plugins tab's
  field takes the same forms (`<url> --path <subfolder>`).
- The approval screen: the components, their permissions and hosts, the
  code's entry points, the MCP servers it ships and requires.
- `tracks plugin update` shows the manifest's and the code's diff; a
  change to either asks again.
- Disabled plugins stay installed and are hidden from tracks.

### Checking a plugin

`tracks plugin check <folder>...` validates one or more plugin folders
with the same manifest and file checks install runs (`plugin.Load`),
without touching the store, daemon, tmux or the network, so it runs on a
bare CI runner. Pass `--json` for a JSON array of
`{folder, name, protocol, ok, problems, warnings}`.

A plugin repo's CI needs not all of Tracks: each release also carries
`tracks-plugin-check-<os>-<arch>`, a program built from the same code
(`internal/plugincheck`) with the same arguments, output and exit codes, and
nothing else of Tracks in it. `actions/plugin-check` is a GitHub Action that
downloads it, checks it against the release's `SHA256SUMS`, runs it on each
plugin and fails a plugin without a `README.md`.

It also reports a setting's `description` that is blank, runs over
200 characters, spans lines, or sits in a manifest older than protocol 1.2,
and the same for `display_name` (32 characters, protocol 1.3).

Exit codes: `0` when every folder passes, `1` when any has problems, `2`
on usage errors.

Editors can check `plugin.yaml` as you write it using the Draft 2020-12
JSON Schema in `docs/plugin.schema.json` by putting this line at the top
of `plugin.yaml`:

```yaml
# yaml-language-server: $schema=https://raw.githubusercontent.com/bluegardenproject/tracks/main/docs/plugin.schema.json
```

Rules JSON Schema cannot express (that referenced files exist and stay
inside the plugin's folder with symlinks followed, that
`defaults.engine` is among the plugin's `engines`, that a setting's
`default` is in its `values`, and that names and `trains` references
match) stay in `tracks plugin check`.

### Plugins on the relay

The relay stays a star per track; plugins add no rules:

| Part | On the relay as | Rules |
|---|---|---|
| A `train` component | An instance with its own handle (`daily-errors`, from the title its track gave it), as the reviewer | Sends to its track, reads what's addressed to it; its identity comes from its MCP token |
| A `track` component | A track like any other, with its own relay | As work and plan tracks, side tracks included |
| Code | Nothing of its own: a handler returns an envelope, which Tracks checks against the manifest and posts under the instance's handle | The kinds and recipients the manifest's `relay` declares |

Messages to and from plugins are data: fenced for agents, plain JSON for
code, never instructions. The Relay Station shows a plugin's messages as
any other's, with the train's label (`[Acme Logs] daily errors`) beside
the handle.

### The first plugins

In order, each adding one capability:

1. **Investigator**: one-shot, read-only; the reviewer's shape.
2. **Research agent**: one-shot, read-only, several at once, one per
   topic; needs `hosts` (a train's sandbox, trains.md "Open").
3. **Watcher**: long-running; needs event handlers.

## Many instances, picked by the track

Every train, built in or a plugin, runs as several instances in one
track, or side track, at once: three reviewers on three checkouts, a
research agent on four topics. The track's agent picks the agent a task
needs and starts as many as it takes. So a train's state (its folder, its
hidden session, its run marker, its place on the relay) is per instance,
keyed by its handle, for every kind alike; the manifest says what an
agent is, not how many may run. Several reviewers in a track (one per
target, [review.md](review.md)) is the first.

The track's agent finds them with `agents_list` (an MCP tool, and the
CLI), which returns the built-in trains and the installed plugins'
manifests; it starts each with `tracks train new <kind> --task …`. No
cap; a setting may ask the user before more than N run.

## Three layers, and a fourth to invent

### 1. The manifest: what an agent declares

Decided: see "Plugins" for the manifest and what Tracks enforces.

### 2. The envelope: a message, versioned

A message keeps its free-text body, always fenced as data, and gains the
fields Tracks acts on:

```json
{ "v": 1, "id": 42, "from": "watch-000123", "to": "track", "kind": "event",
  "at": "…", "outcome": "blocked",
  "refs": { "prs": ["https://…/pull/234"], "files": ["internal/relay/relay.go"],
            "urls": ["https://app.datadoghq.eu/logs?…"] },
  "body": "CI failed on lint: …" }
```

- Kinds are `report`, `event`, `question` and `answer`, which a train may
  declare in `relay.sends`, and `message`, the track's follow-up to a train
  or side track, which only `@track` sends. A one-shot train that reported
  stays in its pane: a `message` wakes it, and it answers with a new
  report.
- `outcome` sets the badge: no more parsing `REVIEW OUTCOME:` lines.
- `refs` link PRs and https URLs in the Relay Station, where a plain click
  opens them, and feed overlap detection.
- Today's messages are the envelope without the new fields: agents of
  today keep working.
- Built: `outcome` (`pass`, `blocked`, `done`, `needs-input`) and `refs`
  (PR URLs, `#123` for a PR of the track's repo, repo-relative files, any
  other `https://` URL; at most 20), checked in `internal/relay`; `tracks relay send --outcome
  --ref`; the reviewer's report and `@github`'s events set them.

### 3. Tracks as an MCP server: how agents use Tracks

Decided, and built first. `tracks mcp` is a stdio server each agent's
engine starts; it talks to the daemon over its socket. Tracks offers its
features as typed tools instead of commands described in prompts:
`relay_send`, `relay_read`, `relay_wait`, `relay_who`, `proxy_status`,
`panes_list`, `review_ask`, `agents_list`, `train_new`, …

- **Identity**: Tracks gives each agent instance a token of its own, in
  its pane's environment; the server reads it, so the sender is certain
  (the tokens trains.md leaves for later, solved for all) and the
  engine's config holds no secret.
- **Capabilities**: the server shows an agent only the tools its
  manifest lists, by its identity.
- **The gateway**: a plugin's own MCP servers are started by Tracks'
  server, not the engine, and their tools passed through under the
  server's name (`jira_search`), only to the agents of that plugin's
  components. The engine knows one server, `tracks`, whatever plugins
  are installed: no per-plugin config, nothing written into a worktree,
  the same for every engine, and every call checked against the
  manifest and audited. Remote servers that log in with OAuth would
  need Tracks to run the login: open.
- **Trust, automatic**: the engine trusts one server, set up by Tracks;
  the plugins behind it are trusted by the user's approval on install.
  - Claude: `--mcp-config` per session (servers from it get no project
    approval prompt), and `mcp__tracks` allowed in the `--settings` file
    Tracks already passes.
  - Cursor: no per-session MCP flag, but the hooks plugin Tracks
    already passes with `--plugin-dir` can bring MCP servers: a
    `.mcp.json` at its root. It's trusted without a prompt; never pass
    `--approve-mcps`, which approves the repo's own servers too and
    remembers it. Tool calls run without asking under `--force` (work
    and review tracks); plan and ask tracks ask once, and trains get an
    allow rule, `Mcp(<server id>:*)` (see "The spike: Cursor").
- **Discovery**: tools carry their schemas; the prompts shrink.
- **Receiving** stays the pointer, then `relay_read`: the agent CLIs don't
  act on a server's notifications.
- The CLI stays for engines without MCP.

#### The spike: Cursor

Done on 2026-11-27, with `cursor-agent` 2026.11.22. It works through
the plugin folder; nothing goes into `~/.cursor/mcp.json`.

| Question | Finding |
|---|---|
| Does a `--plugin-dir` plugin load MCP servers? | Yes: `<plugin>/.mcp.json` (or `mcp.json`), `{"mcpServers": {…}}`, at its root. The server's id is `plugin-<plugin folder>-<server>`. Skills (`skills/<name>/SKILL.md`) load too; rules (`rules/*.mdc`) are read but weren't seen in context |
| Trusted without a prompt? | Yes, with no flag. A repo's `.cursor/mcp.json` server in the same run doesn't start; `--approve-mcps` starts it and records the approval in `~/.cursor/projects/<workspace>/mcp-approvals.json` |
| Does the pane's environment reach the server? | Only HOME, PATH, SHELL, TERM, TMPDIR, USER and a few more, plus the config's `env`: `"env": {"TRACKS_AGENT_TOKEN": "${env:TRACKS_AGENT_TOKEN}"}` passes it. Each session starts its own server process, so parallel sessions each get their own token |
| Do tool calls ask? | Not under `--force`. Under `--mode plan`, `--mode ask` and `-p`, they're rejected (`-p`) or ask "Run this MCP tool?" (interactive), unless `<workspace>/.cursor/cli.json` allows them: `{"permissions": {"allow": ["Mcp(<server id>:*)"]}}`, one server's tools only |
| Does `--add-dir` give read access? | Reads aren't confined with Cursor's sandbox off: a plan-mode agent read outside its workspace with and without it. It matters only with the sandbox on (not tried) |
| Other | `cursor-agent mcp list` ignores `--plugin-dir`. MCP tools load lazily |

The setup, one file added to the hooks plugin (the folder named
`tracks`, so the server's id is `plugin-tracks-tracks`):

```
<hooks>/tracks/.cursor-plugin/plugin.json   {"name": "tracks-hooks"}
<hooks>/tracks/hooks/hooks.json             as today
<hooks>/tracks/.mcp.json                    {"mcpServers": {"tracks": {
    "command": "/abs/path/tracks", "args": ["mcp"],
    "env": {"TRACKS_ID": "${env:TRACKS_ID}",
            "TRACKS_AGENT_TOKEN": "${env:TRACKS_AGENT_TOKEN}"}}}}
```

Plan and ask tracks run in the user's checkout without `--force`, so
Cursor asks once, in the track's pane, before the first `tracks` tool
call ("Run once / Allowlist MCP Tool / Reject / Skip"). Settled
(2026-11-27): that's fine, since those tracks are interactive. Trains
run headless, where an unanswered call is rejected, but in Tracks' own
folders, where Tracks writes `.cursor/cli.json`'s allow rule itself.
Later, to save the question: a hook that allows only `tracks` calls
(Cursor's `beforeMCPExecution`, Claude's `PreToolUse`), which Tracks
already installs hooks for.

The same holds for a server a plugin requires (`requires_mcp`, e.g. the
user's Datadog): Cursor and Claude ask as they would without Tracks;
the user set the server up and has the say.

### 4. Programmable messages: to invent

The first three layers are plumbing. This is where the protocol can do
something new: **a message that carries logic**, which Tracks runs, not
the agents, with the user as the final say.

#### The idea

A message carries, beside its words, a small contract: **when** something
happens (a trigger), **if** something holds (a guard), **do** something
(an effect). Tracks evaluates it; delivering or reading the message, or an
event later, runs it.

```yaml
kind: proposal
body: "I'll rework relay.go; hold your edits to it until my PR merges."
contract:
  lease: { files: ["internal/relay/relay.go"], holder: side-000123, until: "pr(side-000123).merged" }
  on_conflict: { notify: [holder, track] }
```

```yaml
kind: task
to: side-000456
body: "Rebase onto main and re-run the tests."
contract:
  when: "pr(232).merged"
  do: deliver            # the message waits, then delivers itself
```

```yaml
kind: proposal
body: "Merge order: #232, then #233, then #235."
contract:
  when: "all(ci_green(232, 233, 235))"
  do: { ask_user: "Merge in this order?", then: merge_in_order }
```

#### Kinds of contract worth trying

- **Deferred delivery**: a message that waits for an event (a PR merging,
  CI going green, a train finishing, a time) and delivers itself then.
- **Leases**: a claim on files or a branch, with an expiry, that Tracks
  checks against the agents' changes and the overlap notices; side
  tracks' conflicts turn into agreements made up front.
- **Commitments**: "I'll report by 16:00, or by the time CI finishes";
  missing one is a signal, to the main track or the user.
- **Read receipts with consequences**: on read, ask for an answer within a
  time, or escalate to the user.
- **Proposals and votes**: side tracks agree on an order, a split, a
  design; the user breaks ties or approves.
- **Gates**: an effect that needs the user's approval, shown in the Relay
  Station as Approve / Deny, and waits for it.

#### Rules that keep it safe

- **Tracks runs contracts, never an agent's code.** A message from one
  agent can't run anything in another's session: that's the prompt
  injection the fenced-data rule keeps out today.
- **A small vocabulary, not a language**: a fixed set of triggers (merged,
  CI, train done, read, delivered, time), guards over Tracks' own state,
  and effects (deliver, notify, lease, ask the user, set a badge, merge
  after approval). New ones are added to Tracks, not written in messages.
- **Effects within the sender's manifest**: a contract can't do what its
  sender couldn't.
- **The user's gate**: whatever changes code, merges, or reaches outside
  the machine asks the user first, in the Relay Station or as a
  notification. The user can cancel any contract, any time.
- **Audited**: every trigger and effect is a notice on the relay, so the
  Relay Station shows what ran, when and why.

#### Other directions to keep open

- **A shared board** instead of, or beside, messages: tasks, claims and
  their states the agents read and update, as a team's board, with the
  relay for the talk around it.
- **Typed channels**: a channel per concern (a PR, a file, a release)
  rather than per agent.
- **Negotiation as a first-class thing**: proposals, counter-proposals and
  acceptance, with the user as the one who can always decide.

## Plugins, settings and policies

The Reviewer is to become a plugin, and Tracks' first policies (the
GitHub ones of [trains.md](trains.md), "Side tracks and GitHub's events")
decide what happens on an event. A plugin needs both, through the
interface, in both directions:

- **Plugin → Tracks, in its manifest**: its settings as a schema (name,
  type, values, default: `ask_before_human_replies: bool = false`), which
  Tracks draws in the Plugins tab under the plugin's name; the events it
  subscribes to (`github.conflicts`, `github.ci_failed`,
  `github.review_threads`, `review.requested`, …); and the effects it
  may answer with (instruct a track, ask the user, post a report), so it
  can't do more than it declared.
- **Tracks → Plugin**: events as envelopes (refs to the PR and the
  track, facts, never a comment's text), and the plugin's own settings'
  values, so it reads no config of Tracks'.
- **A policy is a contract**: "conflicts → handle automatically" is
  `when: github.conflicts(pr) do: deliver(side, "Rebase …")`, and "ask
  me" swaps the effect for a gate. Built as a fixed table of triggers and
  effects that Tracks evaluates, Settings → GitHub can become a built-in
  plugin drawn as any other, a change of who declares the rules, not a
  rewrite.

Open: whether Settings → GitHub moves into the Reviewer's plugin or
stays Tracks' own; how a plugin's settings are validated and migrated
across its versions.

## Order

1. The spike: Cursor and MCP. Done.
2. Tracks' MCP server for what exists: the relay, the proxy, the panes;
   identity per instance; `agents_list`.
3. In parallel, apart from 2: the envelope's fields (`outcome`,
   `refs`); the manifest and the plugin store (`tracks plugin …`,
   approval, the Plugins tab). Done.
4. On 3: a registry of train kinds and one of track types, in place of
   the hard-coded `train.Reviewer` and `track.Kinds`.
   - Built (train kinds): `defaults` on train components (protocol 1.1);
     an optional `description` on settings (protocol 1.2); an optional
     `display_name` on the plugin (protocol 1.3), and a `title` on
     `train_start`, for readable train labels and handles; `requires_mcp`
     entries by connector name, and `server` and `tools` to limit a train
     to some of a server's tools (protocol 1.4);
     `train.Registry` combining the built-in reviewer with enabled,
     approved plugins' `<plugin>/<train>` components; `tracks train start`
     and the `train_start` MCP tool (track agents only); Claude-only
     execution with live-loaded manifests/briefs, approval checks on
     start, per-instance train tokens (`agent_tokens.holder`), and
     `requires_mcp` matching/blocking. Track types are next.
   - Protocol 1.5: `git: read|pr` on train components, the Bash
     gate and a pull request for `train_start`, as in "Read-only git for a
     train". Claude only.
5. On 2 and 4: the gateway for plugins' MCP servers, then context
   providers, then event handlers.
6. The first plugins, in `tracks-plugins`: the Investigator, the
   research agent, the Watcher.
7. Programmable messages: deferred delivery and leases first, the two
   that pay off with side tracks, then the user's gates.

## Open

- Decided (2026-12-02): a plugin train gets Tracks' MCP server (for the
  relay) and only the user's MCP servers its manifest names in
  `requires_mcp`; every other configured server is blocked with
  `--disallowedTools mcp__<server>` (running without
  `--strict-mcp-config` so `claude.ai` connectors stay available, and
  using `--tools Read,Grep,Glob,ToolSearch` + `--disallowedTools` instead
  of `--permission-mode plan`, which blocks `mcp__tracks__*` calls).
  `ToolSearch` stays because Claude Code defers large servers' tools
  (the Datadog connector's ~500) and the train reaches them only
  through it. It doesn't wait for servers still connecting: claude.ai
  connectors connect about 2.7 s after launch, the first turn runs at
  about 0.8 s, and no flag or setting waits. So when a required server
  is a claude.ai connector, a `SessionStart` hook holds the first turn
  5 s (`tracks hook --mcp-wait 5`). The blocklist misses servers Tracks can't see (a Claude
  Code plugin's, registered at runtime), so a `PreToolUse` hook on
  `mcp__.*` in the train's settings also denies every MCP tool but
  `mcp__tracks__*` and the required servers', naming `requires_mcp` in
  its reason (`tracks hook --mcp-gate <file in the train's folder>`).
- Decided (2026-12-07): a plugin train can read its own plugin folder (the
  one holding its `plugin.yaml`, the subfolder for a plugin installed with
  `--path`), so a plugin ships reference files and scripts its brief points
  to, read only when needed, instead of putting everything in the brief.
  Its working directory is unchanged, it can't write there, and its prompt
  says where the folder is.
  - Not with `--add-dir`: Claude Code asks, in the train's pane, whether to
    trust a folder given with it, on every start (as for the reviewer, see
    [review.md](review.md)), and the train stalls on the question.
  - Instead the train's own settings file (the one with its MCP `allow`
    rules) allows `Read(//<folder>/**)`: `//` is an absolute path, and one
    `Read` rule covers Grep and Glob (`Grep(path)` and `Glob(path)` rules
    don't match). Nothing allows `Edit` or `Write`, and the train has
    neither.
  - The folder is the path the prompt gives, symlinks resolved. When the
    plugin is linked from a local folder, the link's path is allowed too, as an
    allow rule applies only when the path asked for and the file it
    resolves to both match. A pinned plugin's rule follows its installed
    folder, one per commit.
  - The rules are gitignore patterns, and Claude Code documents no escape
    for their wildcards: a folder whose path has `*`, `?`, `[`, `]`, `\` or
    a control character is refused when the train starts. Spaces and
    parentheses are fine.
  - Cursor: plugin trains run on Claude only, so nothing to change there.
- OAuth for remote MCP servers behind the gateway.
- Follow-up discussion: sandboxing plugins' code and command-running
  trains, Sandcat among the options ("Not in scope, yet").
- How a plugin's settings are validated and migrated across its
  versions.
- Contracts: YAML in a message, or a tool call (`relay_send` with a
  `contract` argument) that Tracks validates against the vocabulary?
- How a contract shows in the Relay Station: waiting, running, done,
  cancelled; and how the user cancels or approves one.
- Leases: enforced (Tracks refuses an agent's change to a leased file, as
  the worktree check catches edits) or advisory (a notice when broken)?
- How much of A2A (Google's open Agent2Agent protocol: tasks, their
  states, message parts) to borrow, while keeping the relay local and
  simple.
