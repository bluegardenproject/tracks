package gitgate

import (
	"sort"
	"strings"
)

// The flags git takes to show a diff, shared by diff, diff-tree, log
// and show. --ext-diff, --textconv and --output are left out on purpose:
// the first two run programs the repo's config names, the last writes a
// file.
const diffFlags = `-p --patch --no-patch -s --raw --stat[=] --shortstat --numstat --dirstat[=]
 --name-only --name-status --summary --check -z -w --ignore-all-space -b --ignore-space-change
 --ignore-blank-lines --ignore-space-at-eol --ignore-cr-at-eol -M#? -C#? --find-renames[=]
 --find-copies[=] --no-renames --diff-filter= -U# --unified= -W --function-context --minimal
 --patience --histogram --word-diff[=] --full-index --abbrev[=] --relative[=] --ignore-submodules[=]
 --no-color --color[=] --no-ext-diff --no-textconv -S* -G* -a --text -R --stat-width= --stat-count=
 -l# --binary --compact-summary`

// How a commit is shown, shared by log, show and rev-list.
const commitFlags = `--oneline --format= --pretty[=] --abbrev-commit --no-abbrev-commit --date=
 --decorate[=] --no-decorate`

// What log and rev-list walk.
const walkFlags = `-# -n# --max-count= --skip= --graph --since= --until= --after= --before= --author=
 --committer= --grep= -i --regexp-ignore-case --all-match --invert-grep --merges --no-merges
 --first-parent --reverse --follow --ancestry-path --left-right --left-only --right-only
 --cherry-mark --cherry-pick --boundary --topo-order --date-order --author-date-order
 --simplify-by-decoration --full-history --parents --children -E -F -P --extended-regexp
 --fixed-strings --perl-regexp --all --branches[=] --remotes[=] --tags[=] --no-walk[=] --count -L*`

// Combined diffs of merges, for the commands that show them.
const mergeFlags = `-m -c --cc --diff-merges=`

// gitSpecs are the git subcommands a train may run, and the exact flags
// of each. Anything else is refused: fetch, pull, checkout, switch,
// reset, commit, push, config, branch, tag, stash, apply, am, rebase,
// clean, gc, worktree, submodule, remote, bisect, archive (writes a
// file), difftool and mergetool (run programs), and every other.
var gitSpecs = map[string]spec{
	"diff":      parseSpec(diffFlags, "--cached --staged --merge-base --exit-code --quiet"),
	"diff-tree": parseSpec(diffFlags, mergeFlags, "-r -t --root --no-commit-id --merge-base"),
	"log":       parseSpec(diffFlags, commitFlags, walkFlags, mergeFlags),
	"show":      parseSpec(diffFlags, commitFlags, mergeFlags),
	"rev-list":  parseSpec(commitFlags, walkFlags),
	"blame": parseSpec(`-L* -w -M#? -C#? -e --show-email -p --porcelain --line-porcelain -l -s -t -f
 --show-name -n --show-number --root --first-parent --abbrev=`),
	"grep": parseSpec(`-n -i -w -v -c -l -L -h -H -E -F -P -G -I -a -o -q -z -p -W -e+ -A# -B# -C#
 --and --or --not --heading --break --full-name --max-depth= --cached --no-color --color[=]
 --files-with-matches --files-without-match --count --line-number --ignore-case --word-regexp
 --invert-match --extended-regexp --fixed-strings --perl-regexp --basic-regexp --only-matching
 --show-function --function-context`),
	"ls-files": parseSpec(`-c -d -m -o -i -s -u -k -z -t -v --cached --deleted --modified --others
 --ignored --stage --unmerged --killed --exclude-standard --full-name --eol --abbrev[=]
 --no-empty-directory --directory --error-unmatch --deduplicate`),
	"ls-tree": parseSpec(`-r -d -t -l -z --long --name-only --name-status --full-name --full-tree
 --object-only --abbrev[=]`),
	"cat-file":   parseSpec(`-t -s -p -e --allow-unknown-type`),
	"rev-parse":  parseSpec(`--verify --short[=] --abbrev-ref[=] --symbolic-full-name --show-toplevel --is-inside-work-tree -q --quiet --show-prefix`),
	"merge-base": parseSpec(`--is-ancestor --fork-point --all --octopus --independent`),
	"status": parseSpec(`-s --short -b --branch --porcelain[=] --long -u*? --untracked-files[=]
 --ignored[=] --ahead-behind --no-ahead-behind -z --ignore-submodules[=] --renames --no-renames
 --find-renames[=]`),
}

// addNoDiffHelpers are the subcommands whose output runs a diff driver
// unless told not to; the gate adds the two flags that stop it, as the
// shell's `git diff` would take them.
var addNoDiffHelpers = map[string]bool{"diff": true, "diff-tree": true, "log": true, "show": true}

const noDiffHelpers = " --no-ext-diff --no-textconv"

func subcommands() string {
	var out []string
	for s := range gitSpecs {
		out = append(out, s)
	}
	sort.Strings(out)
	return strings.Join(out, ", ")
}

// checkGit decides a command whose first word is git.
func checkGit(command string, words []word) Verdict {
	if len(words) < 2 {
		return deny("name a git subcommand. Allowed: %s.", subcommands())
	}
	sub := words[1].text
	if strings.HasPrefix(sub, "-") {
		return deny("git %s: options before the subcommand can run code (-c, --exec-path, --git-dir, …) and are refused. Write git <subcommand> [flags]. Allowed subcommands: %s.", sub, subcommands())
	}
	sp, ok := gitSpecs[sub]
	if !ok {
		return deny("git %s is denied: this train may only read. Allowed subcommands: %s.", sub, subcommands())
	}
	if why := sp.check(sub, words[2:]); why != "" {
		return deny("%s", why)
	}
	if addNoDiffHelpers[sub] && !hasNoDiffHelpers(words[2:]) {
		end := words[1].end
		return Verdict{Allow: true, Command: command[:end] + noDiffHelpers + command[end:]}
	}
	return Verdict{Allow: true, Command: command}
}

// hasNoDiffHelpers says whether the call already carries both flags, as
// words before any --.
func hasNoDiffHelpers(words []word) bool {
	var ext, conv bool
	for _, w := range words {
		switch w.text {
		case "--":
			return ext && conv
		case "--no-ext-diff":
			ext = true
		case "--no-textconv":
			conv = true
		}
	}
	return ext && conv
}
