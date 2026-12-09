package hooks

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/bluegardenproject/tracks/internal/shellx"
)

// PushRules are the permission rules a side track's Claude is given so
// that its own force-push, in a repo that only allows rebase merges, is
// not refused by auto mode, which blocks force-pushes by default. They
// match a prefix; PushGate narrows them to the side track's own branch.
var PushRules = []string{"Bash(git push --force-with-lease:*)", "Bash(git push --force-if-includes:*)"}

// pushGateMatcher selects the tool calls the push gate sees.
const pushGateMatcher = "Bash"

// PushGateCommand is the hook command that enforces the push gate:
// program is the tracks command.
func PushGateCommand(program string) string {
	return shellx.Quote(program) + " hook --push-gate"
}

// pushFlags are the flags of a force-push Tracks allows.
var pushFlags = []string{"--force-with-lease", "--force-if-includes"}

// safeToken reports whether s is made of characters that mean nothing
// to a shell: a command of such words runs exactly the words it shows.
func safeToken(s string) bool {
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case strings.ContainsRune("_./:=@-", r):
		default:
			return false
		}
	}
	return s != ""
}

// withoutQuoted is command with its quoted text taken out, so a commit
// message or a PR body that mentions a push isn't taken for one. Only
// when quoting is plain: with a backslash, a backtick, `$(` or a quote
// left open, the shell may run what's inside the quotes, and command
// comes back whole.
func withoutQuoted(command string) string {
	if strings.ContainsAny(command, "\\`") || strings.Contains(command, "$(") {
		return command
	}
	var b strings.Builder
	var quote rune
	for _, r := range command {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
				b.WriteRune(' ')
			}
		case r == '\'' || r == '"':
			quote = r
		default:
			b.WriteRune(r)
		}
	}
	if quote != 0 {
		return command
	}
	return b.String()
}

// IsForcePush reports whether command, anywhere in it outside quotes,
// runs git push with one of the flags Tracks allows: it has the words
// git and push and a word that starts with a flag.
func IsForcePush(command string) bool {
	words := strings.Fields(withoutQuoted(command))
	flagged := slices.ContainsFunc(words, func(w string) bool {
		return slices.ContainsFunc(pushFlags, func(f string) bool { return strings.HasPrefix(w, f) })
	})
	return flagged && slices.Contains(words, "git") && slices.Contains(words, "push")
}

// CheckPush says why command, a force-push with a lease, isn't the
// side track's own, nil when it is: one plain `git push` command with
// only --force-with-lease and --force-if-includes, to origin, of the
// branch the worktree has checked out, both named. branch is that branch.
func CheckPush(command, branch string) error {
	words := strings.Split(strings.TrimSpace(command), " ")
	for _, w := range words {
		// Only single spaces between safe words: a newline, tab or
		// any shell syntax could start a second command.
		if !safeToken(w) {
			return fmt.Errorf("it must be one plain command of single-spaced words, with no quoting, chaining or substitution (%q)", w)
		}
	}
	if len(words) < 2 || words[0] != "git" || words[1] != "push" {
		return fmt.Errorf("it must start with `git push`, run in the worktree")
	}
	if branch == "" {
		return fmt.Errorf("the worktree has no branch checked out")
	}
	var rest []string
	for _, w := range words[2:] {
		name, value, hasValue := strings.Cut(w, "=")
		switch {
		case !strings.HasPrefix(w, "-"):
			rest = append(rest, w)
		case !slices.Contains(pushFlags, name):
			return fmt.Errorf("%s isn't allowed: only %s", name, strings.Join(pushFlags, " and "))
		case hasValue && name == "--force-if-includes":
			return fmt.Errorf("--force-if-includes takes no value")
		case hasValue:
			// --force-with-lease=<ref>[:<expected>]: the lease is on
			// the branch's own ref.
			if ref, _, _ := strings.Cut(value, ":"); ref != branch {
				return fmt.Errorf("the lease is on %q, not on this worktree's branch %q", ref, branch)
			}
		}
	}
	// Without a remote and a branch, git pushes where its config says
	// (push.default, the upstream), which may be the base branch.
	if len(rest) != 2 {
		return fmt.Errorf("it must name the remote and the branch: `origin %s`", branch)
	}
	if rest[0] != "origin" {
		return fmt.Errorf("it pushes to origin only, not %q", rest[0])
	}
	if !slices.Contains([]string{branch, "HEAD", "HEAD:" + branch}, rest[1]) {
		return fmt.Errorf("it pushes this worktree's branch %q only, not %q", branch, rest[1])
	}
	return nil
}

// BashCommand is the command of p when it's a Bash call, "" otherwise.
func BashCommand(p Payload) string {
	var in struct {
		Command string `json:"command"`
	}
	if p.Tool != "Bash" || json.Unmarshal(p.ToolInput, &in) != nil {
		return ""
	}
	return in.Command
}

// DecidePush is the PreToolUse reply for p, a Bash call, from a side
// track whose worktree at p's directory has branch checked out: "" for a
// call that isn't a force-push with a lease, which is left to the
// engine's own checks, Claude's JSON allowing the track's own, and
// Claude's JSON denying any other, with the reason. A deny wins over the
// allow rules, so this narrows PushRules.
func DecidePush(p Payload, branch string) string {
	command := BashCommand(p)
	if !IsForcePush(command) {
		return ""
	}
	if err := CheckPush(command, branch); err != nil {
		return denyReply("This force-push is denied: a side track may only run `git push --force-with-lease [--force-if-includes] [origin [<its branch>]]` for its own branch, named: `git push --force-with-lease --force-if-includes origin <branch>`; this one is denied because " + err.Error() + ". If the command only mentions a push in text, such as a commit message or a PR body, put that text in a file (`git commit -F`, `gh pr create --body-file`).")
	}
	return preToolUseReply("allow", "a side track's own force-push, with a lease, to origin")
}

// DenyUnreadablePush is the reply when the hook's input can't be read:
// a gate that can't tell what is run denies it.
func DenyUnreadablePush() string {
	return denyReply("The push gate couldn't read the command it was asked about.")
}
