# Plugins v2: composing a Station

**Design, 2026-12-18.** A developer should be able to install a Datadog
plugin to investigate an error today, then use the same investigator in
a feature workflow tomorrow. Neither the plugin author nor the developer
should have to change Tracks to make that second use possible.

**Decided:** design a new plugin contract for Tracks v4. The v3 manifest
was an experiment, not a compatibility target. This doesn't change the
v3 loader or its [protocol](../design/protocol.md). For the subset Core
can check offline, see the [preview manifest](MANIFEST.md). The examples
below illustrate the wider design, not the checker's syntax.

## What belongs where

| Owner | Responsibility |
|---|---|
| Core | Discover contributions, resolve dependencies, enforce permissions and [quality contracts](QUALITY.md), run and recover work. |
| Station | Choose repositories, enabled plugins, configuration, policies and which workflows to offer. |
| Plugin | Package reusable tools, specialists, steps, checks or complete workflows. Declare what they need and provide. |
| Client | Present available actions, collect inputs and show progress, decisions and results. |

Keep company names, ticket systems and delivery conventions out of Core.
A Ledger plugin can depend on Jira, Figma, GitHub, Mixpanel and Datadog.
A Tracks Engineering plugin can use the same GitHub integration without
needing the rest. A workflow shouldn't require a particular model or
client just because its author used one.

**Proposed first-party example:** offer a general feature workflow in
Tracks Engineering and use it to develop Tracks itself. Give it the same
interfaces and permission checks as a privately distributed plugin. A
Ledger preset should only have to describe what Ledger does differently.
Whether to bundle any plugin with Tracks is open.

Keep packages independently versioned. For instance, a private Ledger
repository could hold `plugin.yaml`, `workflows/`, `trains/`, `checks/`,
`prompts/` and `knowledge/`. Keep reusable integrations in their own
packages, not copied into each company repository. This is a possible
layout, not a required directory structure.

## Three ways to use one plugin

| User intent | Example | What Tracks exposes |
|---|---|---|
| Explicit launch | Choose **Explore Datadog** and supply a time range. | A user-facing workflow in Quick Access. |
| Ad hoc work | In a plain Track, ask which errors spiked after a release. | The Main Track can discover a log query or request an investigator Train. |
| Composed work | During incident investigation, correlate traces with a Mixpanel funnel drop. | A workflow can call both plugins and consume their findings without opening another UI. |

**Decided:** support all three paths. A workflow can also call a reusable
workflow. For example, run analytics verification against an existing PR
or as part of a feature. It must produce the same kind of evidence in
either case. A caller can require more checks, never fewer than the
applicable policy.

**Proposed vocabulary:** a *capability* describes an operation, such as
querying logs. A *specialist* describes an agent role that can use approved
operations. A *step* describes work to perform. A *gate* decides whether
the evidence satisfies a requirement. A *workflow* coordinates these
pieces. A plugin needn't provide all of them. It may also supply supporting
instructions, knowledge, settings, templates or environment requirements.
See [workflow execution](WORKFLOWS.md) for how these become work in a run.

## From installation to Quick Access

Keep three choices separate:

1. **Installed on a host.** The package and its dependencies are available
   to Core. Show which additional packages, permissions and configuration
   are needed before the user commits to installation.
2. **Enabled in a Station.** The Station selects the capabilities it will
   use and configures them. One installation may serve two Stations with
   different accounts. Use references to credentials, not secrets in the
   plugin, exported preset or run history.
3. **Exposed to users.** Offer the Station's user-facing workflows as
   [Quick Access actions](UI.md#quick-access). Keep internal workflows,
   Trains, checks and raw capabilities out of the menu. Visibility isn't
   authorization. Installing a dependency mustn't silently add actions,
   enable behaviour in an existing workflow or grant access to data.

Core supplies the catalogue to clients and agents. Include a stable,
plugin-qualified identity, display title, intended use, input and output
descriptions, permissions, availability and the reason for any missing
requirement. A label can change without breaking a reference. The Main
Track should know what it can delegate without the user explaining which
plugins are installed. Discovery doesn't grant permission to invoke them.

**Illustrative manifest excerpt**, not a schema:

```yaml
name: ledger-engineering
workflows:
  - name: live-app-feature
    title: Ledger Live-App Feature
    category: implementation
    description: Implement a feature from a Jira ticket and an optional design.
    keywords: [jira, figma, live-app]
    definition: workflows/live-app-feature.yaml
```

The example identifies `ledger-engineering/live-app-feature` as a workflow
by its collection. A `kind` field is another option. The title and search
terms come from the plugin; the client chooses how to render them.
`implementation` helps people find an action. It doesn't confer write
access or select an execution policy.

## Extending an existing workflow

**Decided direction:** make the common case selectable in the UI. A user
shouldn't have to fork a definition, edit YAML or draw a dependency graph
to add a design check. The base workflow declares where it accepts
extensions. Plugins advertise compatible contributions. Core shows the
combined steps, including their origin and which are mandatory.

For instance, a Figma plugin could declare these contributions once for
use in any compatible workflow:

```yaml
name: figma
extensions:
  - name: import-design
    title: Import design context
    contributes_to: requirements
    inputs: [figma_url]
    outputs: [design_reference]
  - name: verify-design
    title: Verify design
    contributes_to: verification
    inputs: [design_reference, rendered_build]
    outputs: [design_comparison]
```

Context providers, specialist assignments, actions, gates, monitors and
sub-workflows can contribute at different points. A comparison produces
evidence; the applicable gate defines which differences are acceptable.

**Example:** in the Station's workflow settings, select **Implement a
feature**, enable **Import Jira ticket** and **Verify design**, then save
as **Ledger Live-App Feature**. Later, enable **Verify tracking** from
Mixpanel. A running feature keeps the definition it started with.

```text
Ledger Live-App Feature                  Based on: Implement a feature
  Requirements
    [✓] Gather requirements              Tracks Engineering · required
    [✓] Import Jira ticket               Jira
    [✓] Import design context            Figma
  Verification
    [✓] Run repository checks            Station · required
    [✓] Verify design                    Figma
    [✓] Verify tracking                  Mixpanel
    [ ] Verify instrumentation           Datadog
  Delivery
    [✓] PR delivery and follow-up        GitHub
```

Three levels of customization should use the same runtime:

- Enable compatible extensions in an existing workflow.
- Save a named preset locally or distribute it in a plugin. Refer to
  the base and the selected contributions rather than copying the base.
- Author an independent workflow when the objective differs. An incident
  investigation needn't inherit feature delivery.

**Proposed representation** of the preset above:

```yaml
extends: tracks-engineering/feature
extensions:
  requirements: [jira/import-ticket, figma/import-design]
  verification: [figma/verify-design, mixpanel/verify-tracking]
  delivery: [github/pr-delivery]
defaults:
  pull_request: draft
```

An extension point needs more than a stage name. For example, **Verify
design** needs a design reference and a rendered build. **Import design**
can run alongside Jira intake if the user supplied a Figma URL, or wait
for Jira to supply it. These dependencies, not checkbox order, determine
what can run in parallel. If two extensions request the same input, ask
once when the meanings and constraints agree. Surface conflicts before
launch rather than silently picking a value.

## Inputs and delivery

Plugins describe inputs; clients generate the form. The Ledger example
asks for a Jira ticket, optional Figma URL and additional instructions.
Enable GitHub delivery and it also offers **Pull request**. Don't ask for
information already available from the Station or an earlier input.

| Value | Requested outcome |
|---|---|
| `none` | Implement and verify locally. Don't create a PR. |
| `draft` (default) | Open a draft. Leave promotion to the user. |
| `ready` | Make the PR ready for review only once the required gates for that transition pass. |

None of these authorizes a merge. A selected mode doesn't override a
required approval to push or open a PR. If checks require a remote PR,
make the ordering explicit. Don't silently push in local-only mode or
present an unrun check as passed. Whether this selector is supplied by
a shared delivery plugin or a standard input library is open.

## Resolution and open questions

**Proposed:** before launch, show the effective workflow, including
transitive dependencies, mandatory gates and requested access. Check for
cycles, incompatible versions, missing providers and conflicting inputs.
Explain the affected step and remedy. Never quietly drop a required check.
Bind the resolved versions, configuration references and contract to the
run. Recheck authorization at use time; version pinning mustn't preserve
revoked access.

**Open:** exact manifest and extension contracts; version selection and
upgrade review; how to choose between providers of the same capability;
how much a preset can override; and whether authors need executable
extensions beyond declarative definitions and existing tools. YAML and
Markdown are candidates, not a decision to embed a scripting runtime.
