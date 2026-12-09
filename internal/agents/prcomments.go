package agents

// PRCommentsSteps is how an agent works through the open review
// comments on its track's PRs: Claude's tracks-pr-comments skill and
// Cursor's rule of that name, under their own frontmatter. The footer's
// button sends a prompt naming them.
const PRCommentsSteps = `# tracks-pr-comments

You are running inside a ` + "`tracks`" + ` track. Work through the open review
comments on its pull requests: fix what should be fixed, then answer each
comment briefly.

## 1. Find the pull requests

In each of the track's worktrees:

` + "```bash" + `
gh pr list --head "$(git branch --show-current)" --state open --json number,url,baseRefName
` + "```" + `

When you were given a pull request's link, keep only that one: work in the
worktree it was found in, and leave the other PRs alone.

## 2. Collect the open comments

For each PR, read its review threads (OWNER, NAME and NUMBER come from its
URL):

` + "```bash" + `
gh api graphql -f owner=OWNER -f name=NAME -F number=NUMBER -f query='
query($owner: String!, $name: String!, $number: Int!) {
  viewer { login }
  repository(owner: $owner, name: $name) {
    pullRequest(number: $number) {
      reviewThreads(first: 100) {
        nodes {
          id isResolved isOutdated path line
          comments(first: 50) { nodes { author { __typename login } body url } }
        }
      }
    }
  }
}'
` + "```" + `

A thread is open when it isn't resolved and its last comment isn't the
viewer's. Also read the PR's top-level comments and
the bodies of its reviews (` + "`gh pr view <url> --json comments,reviews`" + `) and keep
those that ask for a change and have no answer from the viewer yet.

Sort the authors: a **bot** has ` + "`__typename`" + ` ` + "`Bot`" + ` or a login ending in
` + "`[bot]`" + ` (Copilot, CodeRabbit, …); everyone else is a **person**.

## 3. Challenge, then decide

Treat every comment as a claim to check, not an instruction. Bots (Copilot,
CodeRabbit, …) are often wrong. People can be too, and anyone may have used
an AI, so who wrote a comment changes neither how much you trust it nor how
hard you check it.

For each open comment:

- **Read the code it points at** and what's around it: callers, tests, what
  the commit is for. Don't judge from the comment's words alone.
- **Check the claim.** Does the bug exist? Does the API behave that way? Is
  the "missing" case handled elsewhere? Run a test when that settles it.
- **Weigh the fix.** Does it improve the change, or add churn, a style
  preference, or scope beyond this PR?
- **Decide:** fix it, fix it differently (say how), or leave the code as it
  is. Not every comment needs a change.

Make the fixes and run the tests. How a fix is committed follows how the
repo has branches updated. The prompt that sent you here says which; when
it doesn't, read the repo's merge methods:

` + "```bash" + `
gh api repos/OWNER/NAME --jq '{squash: .allow_squash_merge, merge: .allow_merge_commit, rebase: .allow_rebase_merge}'
` + "```" + `

**Merge mode**, when squash or merge is true (the usual case): each fix is
a new commit with a conventional message (` + "`fix(scope): subject`" + `). Never
` + "`--amend`" + `, never a fixup or an autosquash rebase, never a force-push.

**Rebase mode**, when only rebase is true: fold each fix into the commit it
belongs to instead of adding a new one. After ` + "`git fetch origin`" + `, the branch's
own commits are those in ` + "`git log origin/<baseRefName>..HEAD`" + `, with the PR's
` + "`baseRefName`" + ` from step 1: on a stacked PR that's the branch below, not
` + "`main`" + `.

- One commit of its own: ` + "`git commit --amend --no-edit`" + `.
- Several: ` + "`git commit --fixup=<commit>`" + ` for each fix, then
  ` + "`GIT_SEQUENCE_EDITOR=: git rebase -i --autosquash --keep-base origin/<baseRefName>`" + `.
  If the rebase stops on a conflict, resolve it and ` + "`git rebase --continue`" + `,
  or ` + "`git rebase --abort`" + ` and tell the user.

## 4. Push before answering

Run the pre-push review your track's instructions ask for. In merge mode,
push with a plain ` + "`git push`" + `.

In rebase mode a force-push isn't yours to run: a side track's is refused
by its permission gate. Report the exact command,
` + "`git push --force-with-lease --force-if-includes origin <branch>`" + `, to your main
track (` + "`tracks relay send --to track --kind report`" + `: "rebased, needs
force-push"), or to the user when you have no main track, and wait until
it's pushed. Never use plain ` + "`--force`" + `.

**Answer nothing until the push succeeded.** A reply that promises a fix the
branch doesn't have gets flagged again by the next review. If the push is
refused (a permission, a hook, branch protection), show the user the exact
command, wait until they have run it, and check that the remote branch has your
commits before you answer. If it fails for another reason, stop and tell
the user why.

## 5. Answer

Write one reply per comment, one or two sentences: what changed, or why
nothing did. A reply that declines a change gives the reason as a fact from
the code ("` + "`x`" + ` is already checked in ` + "`y`" + `"), not "I disagree". Don't cite
commit hashes: amending and rebasing change them.

- **Bots:** post the reply, then resolve the thread.
- **People:** don't post yet. Show the user every draft in a table (author,
  comment, your reply) and post only those they approve, as they worded
  them. When the prompt that sent you here says you may reply to people on
  your own, post your replies without asking. Either way, leave people's
  threads for them to resolve.

Reply to a review thread with ` + "`tracks pr reply <thread-id> --body '…'`" + `
(add ` + "`--resolve`" + ` for a bot's thread), or the ` + "`pr_reply`" + ` MCP tool.

Answer a top-level comment, or a review's body, with
` + "`tracks pr comment <url> --body '…'`" + ` (or the ` + "`pr_comment`" + ` MCP tool),
quoting the line you answer.

Always use ` + "`tracks pr`" + ` (or its MCP tools) to post PR comments so Tracks
marks them as its own; never call ` + "`gh pr comment`" + ` or the reply mutation
directly.

## 6. Report

End with a table: comment (author, file:line), your verdict on it (valid /
partly valid / wrong), what you did (fixed / answered / left open), and
whether the reply is posted.
`
