# Workflow engine: from definition to handoff

**Design, 2026-12-18.** A workflow author can prescribe a repeatable
review process without knowing how many parts tomorrow's feature will
have. The Main Track can split that feature into assignments without
being allowed to waive review. Core must be able to explain both choices
after a restart.

This is the execution model for [Plugins v2](PLUGINS.md) and user-defined
workflows. The examples are design cases, not runnable definitions or
claims about the preview.

## What we learned from daily use

| Today | What the workflow should take over |
|---|---|
| A feature often starts with a short Jira ticket and a Figma link. The user selects repositories for context. | Gather the brief and design, discover affected repositories, distinguish reference access from proposed writes, then ask about unresolved product choices. |
| Independent review happens before push, but the user still checks that PR comments are addressed. | Keep the review requirement and follow the PR through CI, changes and re-verification to the agreed handoff. |
| A large feature doesn't reliably lead to useful delegation. | Plan from dependencies and integration risk. Use a Side Track where it buys independence, not to meet an agent quota. |
| A bug investigation can mean repeatedly asking an agent to fetch data, reproduce the bug and interpret the results. | Commission investigators, compare hypotheses against evidence and return a finding and options. Don't assume permission to implement a fix. |

## A definition, a plan and a history

**Decided:** a step isn't a row that can be checked off only once. Separate
what the author defines from what the orchestrator plans and what actually
happens.

| Layer | What it contains | Example |
|---|---|---|
| Workflow definition | Reusable stages, steps, extension points, allowed transitions, constraints and handoff. | Implementation may delegate. Each change needs independent review. |
| Resolved workflow | The definition with selected [extensions](PLUGINS.md#extending-an-existing-workflow), versions, inputs and Station requirements for this run. | This feature also needs a Figma comparison. |
| Run plan | Task-specific assignments, owners, dependencies and instances of steps or sub-workflows. | Build the UI and API independently, then connect them. |
| Execution history | Attempts, decisions, outputs, evidence and changes to the plan. | UI review found three issues on revision A; the next review passed on B. |

A **stage** groups related work. It doesn't imply that everything inside
it runs in order. A **step** can appear at several points in a definition,
be selected during planning or be used by several assignments concurrently.
An **assignment** states an objective and who owns it. An **attempt** records
one execution, even if it failed or its result later became stale.

For example, two independent reviews of API and UI are two uses of the
same step, not two retries. Repeating the UI review after a fix is a new
attempt for the UI assignment. Keep both results and the inputs each saw.
Changing owner or model doesn't create a fresh acceptance contract.

## How much the orchestrator may decide

| Mode | What the author fixes | What the Main Track may decide |
|---|---|---|
| **Static** | Steps, dependencies, branches, repeat conditions and limits. | Execute the declared process and follow its outcomes. No invented steps. |
| **Adaptive** | Stages, permitted delegation, constraints, gates and handoff. | Plan and revise assignments inside that envelope. |
| **Dynamic** | Objective, allowed capabilities, boundaries and acceptance criteria. | Design the plan and select steps using the available capabilities. |

**Decided:** support predictable static processes as well as agent-led
planning. A static process can fan out, branch and loop. It makes the
procedure predictable, not the model's output. Dynamic planning never
implies unrestricted permissions.

**Proposed:** choose a default per workflow, with narrower rules per
stage. Use adaptive planning and implementation for features but static
verification and delivery. A PR review could be static throughout.
An exploratory investigation might allow a dynamic plan. A child workflow
must respect the constraints it inherits.

## Worked example: Ledger Live-App Feature

1. **Intake.** The user explicitly selects the workflow in Quick Access.
   Read the ticket and linked design through the enabled integrations.
   Don't invent requirements from an inaccessible source. Surface missing
   access and ask whether to wait or proceed without it where permitted.
2. **Clarification.** Investigate code questions internally. Ask the user
   about missing product intent, conflicting requirements and necessary
   approvals. Record answers so the user isn't asked again after restart.
3. **Planning.** Agree on the intended result and evidence. For a small
   change the Main Track may implement it directly. For a larger one it
   could propose the assignments below.

| Assignment | Depends on | Example owner |
|---|---|---|
| A. Implement API integration | Agreed interface | API Side Track |
| B. Build UI components | Agreed interface and design | UI Side Track |
| C. Implement tracking | Agreed event contract | Analytics Side Track |
| D. Connect UI to API | A and B | Main Track |
| E. Exercise integrated behaviour | D | Test owner |
| Verify combined result | C and E, including the revisions they depend on | Designated verifiers |

A, B and C can start together if they have the inputs, independent work
areas and capacity. D needn't wait for C. Each code assignment may invoke
the same **implement and verify** workflow. A Train can supply specialist
evidence without taking ownership of a branch. Integrate and verify the
combined result even if every individual assignment passed.

4. **Verification and correction.** Run repository checks, independent
   review and applicable design or tracking checks. Distinguish evidence
   that instrumentation exists from evidence that a deployed environment
   emitted the expected events. Report precisely what was observed.
5. **Delivery.** Apply the selected [PR mode](PLUGINS.md#inputs-and-delivery)
   and required approvals. If PR follow-up is enabled, route failing CI
   and review findings to the owner. Recheck changed revisions. Escalate
   disagreements and questions requiring a person rather than guessing.
6. **Handoff.** Give QA the agreed output, revisions, evidence, limitations
   and reproduction or test instructions. A downstream GitHub workflow
   can take over here. Neither handoff nor a passing review implies merge.

### A feedback loop, not a fixed number of reviews

A possible execution is `implement → review → fix → review → fix → test
→ review`. Another might pass on the first review. A workflow can also
run review and tests concurrently when they inspect the same candidate.

**Proposed static rule for one assignment:**

```text
Implement a candidate
Repeat within the agreed budget:
    Run the missing or stale required checks on this candidate
    If all mandatory gates pass, return the candidate and its evidence
    If a decision or unavailable dependency blocks progress, surface it
    If there are actionable findings, return them to the owner for a fix
    Re-evaluate which results still apply to the changed candidate
If the budget runs out, escalate with the history; never assume a pass
```

Fixing the last finding isn't itself a passing gate. A late pass for A
can't approve B. A test failure that requires a code change can invalidate
review as well as tests. Apply the [quality contract](QUALITY.md) to the
relevant revisions, inputs and verifier identities. Keep unrelated work
moving. A retry after a transient failure and a fix that changes the
candidate are different events.

### Replanning during a run

Suppose A discovers that the backend must change too. The Main Track
proposes a backend assignment and a new dependency for D. Preserve the
original plan, the reason for the change and evidence for unaffected work.
Revisit B if the interface changes. Don't restart C just because A changed.

**Proposed policy:** allow initial planning and in-scope replanning
automatically. Ask before expanding product scope, writing to an additional
repository or increasing the budget. Show the change, affected work and
alternatives in the decision inbox. If denied, revise within the existing
constraints or report the blocker. These defaults are open, not a grant
of authority. Replanning doesn't silently upgrade plugins or weaken gates.

## Worked example: investigate a bug

Start with a symptom, not necessarily a ticket. The Main Track can ask
several Trains to investigate in parallel:

- Compare errors and traces in Datadog and, where useful, behaviour in
  Mixpanel across versions or cohorts.
- Trace the code path and check recent changes, prior incidents and PRs.
- Set up an approved test environment, vary the suspected conditions and
  record a minimal reproduction or which attempts failed.

Share findings and evidence with the participants who need them, not
every transcript or raw customer record. If the data contradicts the
reproduction, the Main Track can commission a narrower experiment. A
specialist question needn't interrupt the user. An unresolved decision
about risk, access or scope does.

The handoff is a supported root cause **or** a ranked set of hypotheses,
confidence and gaps, reproduction steps, proposed fixes and trade-offs,
and a regression test strategy. The user can authorize a separate
implementation run using that evidence. An investigation can succeed
without a code change.

## What Core must remember

Keep run state separate from Station Memory and published documentation.
The Relay carries questions and findings; reading a message doesn't finish
an assignment. Persist ownership, dependencies, plan revisions, attempts,
pending decisions, gate results and outputs so a client can reconstruct
the [step view](UI.md#workflow-steps). On restart, reconcile live sessions
and uncertain external effects before scheduling more work. Don't repeat
a push, PR or comment just because its acknowledgement was lost.

## Static preview and open questions

The [review board](MANIFEST.md#compose-a-review-board) exercises nested
calls, parallel branches, a boolean condition, transient read retries and
final human gates. The manifest fixes the graph before launch. A step's
path identifies the invocation; attempts belong to that path. Core records
evidence against the fetched head and the configured agent. Waiting releases
the executor; answering a gate neither invokes the model again nor starts
another step. This doesn't yet implement the adaptive scenarios above.

Start by testing whether sequence, parallel branches with dependencies,
conditions, bounded repetition, delegation, gates and calling another
workflow cover both examples. These are behaviours, not reserved YAML keys.

**Open:** what is an executable step? One option is a common contract for
an agent assignment, command, API operation, sub-workflow, human decision
or deterministic check. Test whether each can describe its inputs, allowed
effects, outputs, evidence, failure, cancellation and recovery without
treating a person waiting to decide as a failed command to retry.

Also open: how to validate plan edits with work in flight, choose safe
parallelism and retry budgets, propagate cancellation and failures through
nested workflows, and decide exactly which evidence a change invalidates.
The step view shouldn't require settling a scripting language or building
a graphical editor first.
