# Plugins v2: preview contract

Use Core to check a plugin and its dependencies **offline**. From the
repository root with [the preview built](README.md#build-the-previews):

```sh
"$preview/tracks-core-v4" plugin check docs/v4/examples/github
"$preview/tracks-core-v4" plugin check docs/v4/examples/github docs/v4/examples/tracks-engineering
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
- Use one regular YAML file up to 128 KiB. Use single-line strings and
  booleans, lists and mappings. No anchors, aliases, merges, explicit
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
Bounded loops, execution adapters, retries, evidence and Station policy
are later [runtime](WORKFLOWS.md) concerns.
