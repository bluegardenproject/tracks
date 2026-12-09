// Package gitgate decides which shell commands a read-only plugin train
// may run: a fixed set of git commands that only read, and, with the pr
// level, GitHub's pull request reads through gh. It reads the command
// the way the shell would, refuses what it can't read exactly, and
// checks each flag against an exact list per subcommand (git accepts any
// unambiguous abbreviation of a long flag, so a blocklist would leak).
// It's pure: the hook that asks it, and the pane's environment that
// backs it (Prelude), are elsewhere.
package gitgate

import (
	"fmt"
	"slices"
	"strings"

	"github.com/bluegardenproject/tracks/internal/shellx"
)

// The levels of a train's git access, as its manifest's git says them.
const (
	Read = "read"
	PR   = "pr"
)

// MaxCommand is the longest command, in bytes.
const MaxCommand = 4096

// Policy is what one train may run.
type Policy struct {
	// Level is Read or PR; "" allows nothing.
	Level string `json:"level"`
	// Repos are the GitHub repos, owner/name, a gh command may name: the
	// pull request's and the origins of the track's repos.
	Repos []string `json:"repos,omitempty"`
	// GH is the absolute path of the train's gh wrapper. A gh command is
	// handed back with it as its first word, so which gh runs doesn't
	// depend on the order of the PATH, which a shell's startup files may
	// change. Empty leaves the word as it is.
	GH string `json:"gh,omitempty"`
}

// Verdict is the answer for one command.
type Verdict struct {
	Allow bool
	// Command is what to run: the command given, with flags added.
	Command string
	// Reason says why not, and what to do instead.
	Reason string
}

func deny(format string, args ...any) Verdict {
	return Verdict{Reason: fmt.Sprintf(format, args...)}
}

// Check decides command.
func (p Policy) Check(command string) Verdict {
	if p.Level != Read && p.Level != PR {
		return deny("this train has no shell: its plugin doesn't ask for git.")
	}
	words, err := tokenize(command)
	if err != nil {
		return deny("%v. Run one plain git command, with nothing around it; put any word that has other characters in single quotes, such as 'HEAD^'.", err)
	}
	switch words[0].text {
	case "git":
		return checkGit(command, words)
	case "gh":
		if p.Level != PR {
			return deny("gh is denied: this train's plugin asks for git: read, not git: pr. Use git commands.")
		}
		v := p.checkGH(command, words)
		if v.Allow && p.GH != "" {
			v.Command = shellx.QuoteIfNeeded(p.GH) + command[words[0].end:]
		}
		return v
	}
	return deny("%s is denied: this train may run git commands that read%s, and nothing else.", words[0].text, ifPR(p.Level, ", and gh pull request reads"))
}

func ifPR(level, s string) string {
	if level == PR {
		return s
	}
	return ""
}

// repoAllowed reports whether a gh command may name the GitHub repo
// ownerName: one of the policy's, or gh's own placeholders for the
// working directory's.
func (p Policy) repoAllowed(ownerName string) bool {
	if ownerName == "{owner}/{repo}" {
		return true
	}
	return slices.ContainsFunc(p.Repos, func(r string) bool { return strings.EqualFold(r, ownerName) })
}

// outside reports whether a word names a path out of the working
// directory: absolute, or going up. git diff compares two such paths on
// the disk, whatever they are.
func outside(w string) bool {
	return strings.HasPrefix(w, "/") || slices.Contains(strings.Split(w, "/"), "..")
}
