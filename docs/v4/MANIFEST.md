# Plugins v2: preview contract

Use Core to check a plugin and its dependencies **offline**. From the
repository root with [the preview built](README.md#build-the-previews):

```sh
"$preview/tracks-core-v4" plugin check docs/v4/examples/github
"$preview/tracks-core-v4" plugin check docs/v4/examples/github docs/v4/examples/tracks-engineering
"$preview/tracks-core-v4" plugin check docs/v4/examples/github docs/v4/examples/review-board
```

The [GitHub example](examples/github/plugin.yaml) describes **Review Pull
Request** as a user-facing workflow. [Tracks Engineering](examples/tracks-engineering/plugin.yaml)
calls that same workflow twice, once for each PR, then checks the two
reports independently. The second plugin declares no GitHub-specific
steps of its own. Omit the GitHub directory from the second check to see
the missing dependency error.

The command reads one `plugin.yaml` per directory. It prints a JSON
catalogue on success, or an error on stderr and exits nonzero without
a partial catalogue. Packages are sorted by name. Contributions keep
their declared order and gain qualified IDs; workflow steps gain inferred
dependencies and workflows report the union of requested permissions.
The output is a report, not another manifest.

This is a **preview**, separate from the v3 checker. It doesn't contact
GitHub, install a package, start a server, create a profile, enable an
action, grant permissions or execute a step. Checking a declaration
doesn't establish that its implementation exists or is safe. The
[design examples](PLUGINS.md) go beyond this first contract.

## Local installation

In [Terminal Settings](README.md#stations-and-settings), select a Station
and open **Plugins**. Try the examples above:

1. Choose **Install local plugin…**, enter the absolute directory of
   `docs/v4/examples/github` on Core's host and select **Inspect**.
   Review the version, dependencies, requested access and contributions.
   Select **Install without enabling**.
2. Install `docs/v4/examples/tracks-engineering` the same way. Dependencies
   must already be installed at the exact required version. Nothing is
   fetched or enabled automatically.
3. Select `github` and enable it in this Station. Then enable
   `tracks-engineering`. A check mark means enabled here. Other Stations
   share the installations but choose independently what to enable.
4. Disable dependents first. To remove a plugin from this profile, first
   disable it everywhere and remove packages that depend on it. Removing
   a Station drops its selections, not the installed manifests.

**Enablement is discovery only.** Core saves the inspected `plugin.yaml` bytes, including
comments, in the preview database. Keep secrets out. No other files are
copied or executed. Editing or deleting the original directory won't
change the installation. To update a local directory install, remove
and reinstall. Enabling a
plugin makes its declarations discoverable; it doesn't grant access,
inject tools into an agent or add a runnable Quick Access action.
New interactive Tracks receive `TRACKS_STATION_ID` and a launch snapshot
in `TRACKS_PLUGIN_CATALOGUE`: a JSON map from enabled contribution IDs
to kinds, omitted above 16 KiB. No descriptions, credentials or approvals.
Use `plugin_catalogue` for the current contracts.

## Review a pull request

1. Install and enable the [GitHub example](examples/github/plugin.yaml)
   as above. Use a Station with **Claude** as its engine. On Core's host
   sign in to `gh` and `claude`. Use a Claude Code version supporting
   safe mode and disabled tools. A review uses your configured model
   and can incur provider charges.
2. In **Settings → Plugins**, open `github` again. Select **Approve
   github/review…**. This lets the workflow read a GitHub pull request
   and send its diff to Claude. Only approve it for code you may share.
   Choose the existing `gh` login or enter a 1Password reference such as
   `op://Engineering/GitHub/token`. Use a read-only token. Core saves the
   reference, never a token field. It calls `op read` at run time and
   supplies the result only to the `gh` subprocesses. No fallback on error.
3. Open that Station (`w` from Grand Central). In **Quick Access**, choose
   **Review Pull Request**, paste a URL of the form
   `https://github.com/owner/repo/pull/123` and select **Run**.
   The Station's engine and model at launch apply. Plain Tracks can
   keep running alongside it. No checkout, comment or GitHub write.
4. Follow the two steps, head revision and findings in Terminal. Esc
   returns to Grand Central without cancelling. Reopen the row there.
   Press `x` to cancel an active run or remove a finished report.

Approval is specific to a Station, workflow and inspected digest. Revoke
it in Settings before changing the credential source. Revoking or disabling
cancels active work; it can't retract data already sent. Enabling again
doesn't restore approval. Changing away from Claude hides the action;
returning to Claude restores it if still approved.

Core runs up to four workflows at once, with two operations at a time per
run. Closing Terminal doesn't stop Core. Restarting Core marks running
work interrupted; it never resubmits it. Runs waiting for human decisions
stay available, including any answers already given. The local database
retains the PR URL, workflow identity and digest, configured agent, step
progress, observed revision and final report until removal. The raw diff
isn't saved as a workflow artifact, but findings may quote it. Treat reports
as sensitive, untrusted text. They refer to the fetched revision, not
necessarily the current PR. The provider checks the head before and after
fetching and rejects empty, malformed or oversized diffs (256 KiB limit).
Findings are limited to 64 KiB. A completed review isn't a passing gate.

## Compose a review board

Install and enable [Review Board](examples/review-board/plugin.yaml) after
`github` in the same Station. Open it in Settings to see the expanded
steps, dependencies and access before approving an action. Approval of
`review-board/pair` covers its nested calls, not the standalone `github/review`
action or any other Station. The two actions in this example are independent:

- **Review two pull requests** calls `github/review` twice. In Quick Access
  choose the action and enter two PR URLs (Tab moves between fields).
  Each review can start as soon as its own read finishes. `left/inspect`
  and `right/inspect` have separate evidence even if given the same PR.
  When both branches finish, open **Decide** (`d`), select a report, check
  its URL, full revision and findings, then **Decide** again. Accept each
  report separately or reject one to stop the run. This records a local
  decision on that snapshot, **not** a GitHub approval or merge.
- **Review with optional second opinion** fetches once and uses a required
  boolean to choose whether another reviewer sees the same diff. Select
  with the arrow keys or click. A transient read failure can retry once.
  Open **Steps** (Enter) to inspect attempts, skipped steps and reports.

To author a variant, give the plugin and action new names, update local
`uses` references, keep `requires` pinned and run the offline check above
with your directory. Use `exposure: action` for the entry point. Core
expands nested workflows and checks **every** operation before offering
approval. Unsupported actions remain visible with a reason in Settings.

| Trusted operation | Accepted input | Output |
|---|---|---|
| `github/read-pr` · capability · `github.pull-requests.read` | `url` from a URL field | `change` (text, in memory) |
| `github/reviewer` · specialist · `agent.invoke` | `change` from a read | `findings` (text) |
| Gate with `human.approve` | `report` from a reviewer's findings | `passed` (boolean) |

These signatures are exact. Core supplies the implementations, never a
command from a manifest. Human gates must be final: nothing can depend on
them except workflow outputs. Export findings or gate results, once per
source, never the raw diff. A run allows up to 32 operations including
at least one unconditional review and at most eight reviews total, with
at most eight workflows on the call stack. A failure
stops scheduling and cancels in-flight siblings. An internal workflow
such as `tracks-engineering/verify-pair` isn't a Quick Access action.

## Git installation and updates

In **Settings → Plugins → Install from Git**, enter a public HTTPS Git
URL or an absolute path to a trusted Git repository on Core's host.
Append `#main`, `#refs/tags/v1.0.0` or `#` followed by a full commit ID
to select a ref. Without a suffix Core uses the remote's `HEAD`. Use a
repository with a regular `plugin.yaml` at its root. Local uncommitted
edits don't count. A server may refuse a fetch by commit ID.

Review the source, commit, package version, dependencies and requested
access. **Install without enabling** fetches again. If the ref moves,
even to another commit with identical declarations, inspect it again.
Core keeps the manifest, Git source and resolved commit in the preview
database. Discovery and restart never need the remote. The commit pin
identifies what you inspected, not who published it.

Choose an installed Git plugin and **Check for updates**. You can edit
the ref suffix, for example to move to the next release tag. The name
and repository must stay the same and the declared `X.Y.Z` version must
increase. An installed dependent that pins the old version blocks the
update, even if disabled. Remove incompatible dependents first. Review
new access requests and disable the plugin in all Stations before
selecting **Apply update**. Confirm, then enable it again where needed.
If a check fails, the installed version is unchanged. No automatic
updates, simultaneous versions or automatic rollback.

Use small, trusted plugin repositories. Git performs a shallow fetch
into a temporary bare repository with no checkout or submodules. The
128 KiB limit applies to the manifest, not the entire fetch. This
preview doesn't use your Git credentials, follow HTTP redirects or
support private HTTPS or SSH remotes. Never put secrets in the URL.

### Core API

Use `hello` to discover these optional API v1 operations. With the
[`call` helper](README.md#headless-core), replace `DIR` with an absolute
directory and `DIGEST` with the `plugin.digest` returned by inspection:

```sh
call '{"version":1,"op":"inspect_plugin","dir":"DIR"}'
call '{"version":1,"op":"install_plugin","dir":"DIR","digest":"DIGEST"}'
call '{"version":1,"op":"inspect_plugin","name":"github"}'
call '{"version":1,"op":"enable_plugin","station_id":"default","name":"github","digest":"DIGEST"}'
call '{"version":1,"op":"plugin_catalogue","station_id":"default"}'
```

`list` includes installed names, versions and digests in `settings.plugins`
and enabled names in each Station's `plugins`. `inspect_plugin` accepts
either a candidate directory or an installed name. Installation checks the
current declaration and dependency snapshots against the inspected digest;
inspect again if anything changed. The digest identifies content, not
publisher trust or consent. `disable_plugin` takes the same fields as
`enable_plugin`; `remove_plugin` takes `name` and `digest`.

For a Git install, use `inspect_git_plugin` with `git` instead of `dir`,
then `install_git_plugin` with that `git` and the returned `digest`.
Installed references also report `git` and `commit`. To inspect an update,
pass the installed `name` and `previous_digest` together with `git` to
`inspect_git_plugin`. Use `update_git_plugin` with those same three fields
and the candidate `digest` to apply it. The old and new digests protect
against concurrent changes to the installation and source respectively.

`plugin_catalogue` returns the Station ID and the enabled
[plugin contracts](../../packages/protocol/plugins.go) in `plugins`
(omitted when empty). Consumers can discover qualified IDs, input and
output contracts, step dependencies, descriptions and requested access.
Omitting `station_id` selects Default. This is the trusted local Core
API, not an authorization boundary between callers or Stations.

`inspect_plugin` by name returns candidate `actions` separately from
declarations, including `inputs`, `preview` and any blocking `problem`.
After enablement, use the following optional operations:

```sh
call '{"version":1,"op":"grant_workflow","station_id":"default","name":"github/review","digest":"DIGEST"}'
call '{"version":1,"op":"list"}'
call '{"version":1,"op":"start_workflow","station_id":"default","name":"github/review","digest":"DIGEST","grant":"GRANT","inputs":{"pr":"URL"}}'
call '{"version":1,"op":"get_run","id":"RUN_ID"}'
```

An optional `credential_ref` on `grant_workflow` selects 1Password.
Use the approval ID from `settings.stations[].actions[].grant` in `list`.
Pass form values as strings, including `"true"` or `"false"` for booleans.
`start_workflow` returns a `run`; `list` includes summaries with per-step
`progress` and `attempts`. Use `get_run` for reports, `evidence` by step
path and the named `results` of a completed run. For a `waiting` run,
read the waiting step's `revision` and its `source` evidence before sending:

```sh
call '{"version":1,"op":"decide_run","id":"RUN_ID","step":"accept-left","revision":"FULL_SHA","decision":"approve"}'
```

Use `reject` to stop instead. Core rejects stale and repeated answers.
`cancel_run` and `forget_run` take the same `id` as `get_run`; only
finished runs can be removed.
`revoke_workflow` takes `station_id`, `name` and `grant`. Never replay
an uncertain launch: inspect `list` first.

## Package

```yaml
schema: tracks/plugin@2
name: example
version: 1.0.0
contributions:
  - name: summarize
    kind: step
    title: Summarize findings
    description: Group related findings by severity.
    permissions: []
    inputs:
      report: {type: text, description: Findings to group}
    outputs:
      summary: {type: text, description: Grouped findings}
```

- `schema` identifies the manifest format. `version` is the independent
  package version. Use three decimal components without leading zeroes.
- Optional `requires` maps plugin names to exact versions. Supply all
  directories explicitly, one version per name. Core rejects missing
  dependencies, incompatible pins and dependency cycles. A version is
  not a source or content pin.
- Use lowercase ASCII identifiers starting with a letter, then letters,
  digits or hyphens, at most 63 characters. This applies to package,
  contribution, step, input, output and choice names. References use
  `plugin-name/contribution-name` even within a plugin.
- Use one regular YAML file up to 128 KiB. Use single-line strings,
  booleans, retry counts, lists and mappings. No anchors, aliases, merges, explicit
  tags, nulls, duplicate keys or unknown fields. Keep secrets out of
  manifests; declarations and diagnostics are visible to the caller.

## Contributions

Declare at least one contribution. `name` is stable and unique within the
package across all kinds. `title` and `description` are required display
text; optional `category` and `keywords` aid discovery.

| Kind | Contract |
|---|---|
| `capability` | An operation another step or agent could request. |
| `specialist` | An agent role with a defined assignment interface. |
| `step` | A reusable unit of work. |
| `gate` | A check with a required boolean output named `passed`. |
| `workflow` | A composition of one or more step instances. |

Non-workflow contributions declare `permissions` explicitly. Use `[]`
for no requested access, or dotted labels such as `github.pull-requests.read`.
These are requests, **not** grants or a list of supported providers.
Workflows cannot override their derived permissions. Only workflows
may declare `exposure: action` to be candidates for Quick Access; the
default is `internal`. This flag does not select a Station or authorize
invocation.

## Inputs and outputs

`inputs` and `outputs` are optional maps. Each field needs a `description`
and a `type`: `text`, `url` or `boolean`. Inputs can also use `choice`:

```yaml
inputs:
  ticket: {type: url, description: Issue to implement}
  design: {type: url, optional: true, description: Optional design reference}
  pull-request:
    type: choice
    description: Requested delivery mode
    choices: [none, draft, ready]
    default: draft
```

Inputs are required unless `optional: true` or a choice default is
provided. A choice lists at least two distinct identifiers. A default
must be one of them. The [delivery convention](PLUGINS.md#inputs-and-delivery)
belongs to the delivery plugin, not to Core. The checker validates the
shape of a contract, not values a user might later enter.

## Workflow steps

Each element of `steps` gives a unique instance `id` and a `uses` target.
Call any contribution in the same package or a **direct** dependency.
Repeated uses have separate IDs; `inputs` is reserved. An instance
doesn't represent a run attempt.

```yaml
steps:
  - id: review
    uses: github/review
    with: {pr: inputs.pr}
  - id: summarize
    uses: example/summarize
    with: {report: review.findings}
outputs:
  summary: {type: text, description: Findings by severity, from: summarize.summary}
```

`with` maps target input names to `inputs.field` or `step-id.output`.
Supply every required input. Types must agree, including the ordered
choices on choice inputs. An optional input without a default cannot
satisfy a required input. Each workflow output must name a matching
step output in `from`. No literal strings, expressions or implicit
environment access in bindings.

Reading a step's output creates a prerequisite. Use `needs: [step-id]`
for extra ordering without data flow. List order does not serialize
independent steps. Core checks all steps, including ones not referenced
by an output, and rejects dependency cycles and recursive workflow calls.
Depending on a nested call waits for the whole call. Two optional step
fields are available:

- `when: inputs.twice` checks a required boolean on the containing workflow.
  Only a leaf other than a gate can be skipped. No other step or output may
  depend on it, including through a parent workflow at runtime.
- `retries: 1` requests extra attempts on a capability (unquoted `0`, `1`
  or `2`, default `0`). Core retries only transient GitHub reads (timeouts
  or HTTP 502–504), never model calls, decisions or authentication failures.

General loops, additional adapters and dynamic assignments remain
[design work](WORKFLOWS.md).
