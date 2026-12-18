# What Tracks v4 is for

Someone asking a question about a repository should be able to open a
Track and start talking. Someone handing over a feature should be able
to leave, come back and see what was built, what was verified and what
still needs their judgment. Neither should have to manage a fleet of
agent terminals.

## Two ways to work

**Interactive Track.** The conversation and working terminal take most
of the screen. Bring in a specialist, run a service or open a shell as
needed. No workflow definition, Station setup or up-front task breakdown
is required. A plain Track still discovers the Station's tools and can
propose starting a workflow when one fits.

**Workflow run.** Choose a named workflow in Quick Access. The objective,
progress, decisions and outputs come first. Talk to the Main Track to
change direction. Inspect an assignment, its messages or the live terminal
when useful. A run with thirty agents still takes one place in navigation.

These can coexist in a Station. A design conversation can outlive several
implementation runs without becoming their parent process.

## One part of a software factory

Take a feature from agreed requirements to a handoff for QA. A team might
already do QA in GitHub and release elsewhere. The workflow ends at the
agreed handoff; it doesn't need to take over the rest of the team's tools.

For example, a plugin could supply **Implement a feature**:

1. The Main Track checks the brief and acceptance criteria. An unresolved
   product choice goes to the user; a question about existing code goes
   to someone who can investigate it.
2. The Main Track chooses the split. Two independent changes can go to
   Side Tracks, or one agent can do the whole job.
3. A Side Track asks a specialist Train for evidence, fixes the change
   and submits it for review. A blocking review returns to the owner.
   Other assignments continue where possible.
4. Tracks checks the required reviews and tests against the revisions
   being delivered. A new commit invalidates evidence tied to the old one.
5. The user gets the agreed [delivery](PLUGINS.md#inputs-and-delivery)
   (local changes, draft PRs by default, or ready PRs), evidence, remaining
   limitations and QA instructions. A merge needs its own authority.

The same machinery should support an investigation that ends in a finding
and no code change. A workflow defines success; the number of PRs or
agents doesn't. See the [worked examples](WORKFLOWS.md) for feature
delivery and bug investigation with independently useful integrations.

## Spend less without lowering the bar

Use a fast, inexpensive model for a well-defined assignment and reserve
more expensive reasoning for the parts that need it. The same
[quality contract](QUALITY.md) applies if the assignment changes hands.
For a large task, the payoff is parallel work that reaches the same
acceptance criteria sooner and at lower total cost. Measure both through
handoff, including retries, review and integration.

## What the user sees

Keep the dark theme, cyan borders, amber focus, rounded frames with titles
in the border, compact layouts, keyboard navigation and editable themes.
Build on the existing [tokens](../../internal/theme/themes/default.yaml)
and [frames](../../internal/ui/widget/frame.go). Change what gets space
on the screen without losing the look of Tracks.

[Grand Central](UI.md#grand-central) shows Stations and what needs the
user across them. A Station shows active work and history. Open a run to
see progress and outputs, then drill down to participants and activity.
The Relay Station's decisions should be reachable without reading the
message log. An agent retrying a failed check is activity, not a request
for human attention.

Replace the footer's flat list of tmux windows with location, status and
attention. [Quick Access](UI.md#quick-access) searches actions, not running
work. Going back from a Train should return to the work being inspected.

## Improve one workflow at a time

Compare runs of the same workflow version. Where did time go? Which
questions repeatedly needed a human? Did fewer review rounds also mean
more defects at QA? Use the answers to propose a change to the workflow,
then measure it on later runs. Keep the version used by each run. Don't
silently change the rules of work already under way.
