# Quality contracts

**Decided:** set acceptance criteria before choosing a model. Judge the
result against those criteria even if another model takes over. A cheaper
model gets no exemptions and an expensive model earns no automatic trust.

- A **contract** says what must be true for an assignment or run to finish.
- A **gate** says who or what verifies one requirement and how.
- **Evidence** records what was verified, against which inputs, and the result.

## Working agreement for building Tracks now

Use the brief, PR, CI and relay. The Main Track enforces the contract
manually until Core can do it. No extra service or file per assignment
is required.

### Before delegation

The Main Track includes these specifics in every Side Track brief. Use
the same checklist when the Main Track implements the change itself.

1. **Outcome:** what the user or caller should observe, including a
   failure case where relevant. Name what is out of scope.
2. **Boundaries:** owned files or interfaces, dependencies, relevant
   [decisions](DECISIONS.md) and what needs agreement before changing.
3. **Gates:** for each criterion, name the check, its verifier and the
   evidence expected. Include any checks only the Main Track can run.
4. **Handoff:** what to return, who integrates it, and when to stop
   retrying and ask for help.

Choose gates by risk and scope. Don't require a live agent for a wording
fix. Don't accept a supervisor change based on a unit test alone.

| Gate | Verifier | Evidence for an implementation |
|---|---|---|
| Behavior | Implementer and test runner | Regression test or repeatable demonstration of each promised behavior |
| Code review | Independent Tracks reviewer | `tracks review` outcome on the current change, with warnings accounted for |
| Architecture | Main Track | Which boundary was checked and how, such as a dependency check or API compatibility test |
| Integration | Main Track or CI | A check exercising the cooperating parts together, identifying their revisions |
| Acceptance | Main Track | Criteria matched to evidence, remaining limitations and the deliverable |

Follow the repo's review and permission rules. Use `make test-v4` for
uncached preview smoke tests. For shared changes, check v3 too. For
concurrent code, exercise the affected packages with `go test -race`.
Use isolated homes, state and worktrees. A review pass doesn't prove
integration; a green CI run doesn't decide whether the brief was met.

### Handoff and remediation

The implementer reports the revision, each required gate's result and a
command, report or CI link the verifier can check. Identify relevant
inputs such as platform, base revision and test fixture. Use the PR or
relay to say what failed or couldn't run, not just what passed.

The Main Track checks the evidence before marking a PR ready. For a
multi-part change, also verify the combined result before declaring the
run complete. Passing the individual PRs isn't enough.

- **Missing, stale or inconclusive:** keep the gate pending. Assign the
  check to someone who can run it. Never count a skipped check as a pass.
- **Failed:** return the failed criterion and evidence to the owner.
  After a change, rerun review and checks for the new revision. Recheck
  integration if a dependency, base or other relevant input changes.
- **Retry limit reached or requirements conflict:** stop automatic retries.
  The Main Track can clarify, split or reassign the work, including to a
  different model. Carry the same contract forward. Escalate decisions
  only the user can make. Never weaken a gate to finish a run.

### Example: reconnecting to a PTY

The Side Track owns a test harness, not the supervisor API. Its target:
detach a viewer while a deterministic child is running, produce output
while detached, then reconnect. Assert that the **same child** accepts
new input, the missing output is visible and the child was started once.
Also check that a child exiting while detached reports its exit instead
of silently restarting.

Return the test command, revision and results. After two unsuccessful
fixes, send the failing sequence to the Main Track. The Main Track runs
the harness against the actual supervisor and checks cleanup. A replay
of a captured transcript alone would miss a replacement process. This
example defines a future acceptance test, not a claim that a PTY exists.

## What Core should enforce

**Proposed:** record the effective contract for each run. Station policy
sets the minimum. Workflows, stages and assignments can add requirements;
plugins can supply verifiers within their approved permissions. A plugin
can't remove a required gate or supply a user's approval.

Bind evidence to the gate, verifier, contract version, revision and relevant
inputs. Core should accept only current results from the designated
verifiers. A relay message saying “done” is not a check result. Preserve
failed attempts, route fixes to their owners and let independent work
continue. Show outstanding gates and their evidence in the run overview.
Acceptance is not permission to merge.

**Open:** the contract format, verifier interfaces, retry budgets and
how to invalidate only the evidence affected by a change.

## Is a cheaper model actually cheaper?

Compare similar assignments under the same workflow and contract versions.
Record the model used on each attempt where known. Count failed attempts,
reviews, verification and escalation in the total, even if another model
ultimately finishes the assignment.

Compare cost per accepted deliverable, elapsed time to acceptance,
first-pass acceptance, abandoned work, human interventions and defects
found later in integration or QA. Keep unavailable costs unknown, not zero.
For parallel work measure elapsed time for the whole run, not the sum of
agent durations. Use those results to guide future assignments, never to
change the verdict on an individual result.
