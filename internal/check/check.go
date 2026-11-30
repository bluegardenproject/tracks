// Package check is what a repo's check is: a name an agent picks and the
// command Tracks runs for it, the arguments the command takes where it
// says {args}, and the end of a run's output (docs/design/trains.md,
// Phase 3 step 5).
package check

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/bluegardenproject/tracks/internal/shellx"
)

// Check is a named command of a repo that says whether a change is good,
// such as its tests or its linter.
type Check struct {
	Name    string
	Command string
}

// Args is where a check's command takes the arguments a run is given.
const Args = "{args}"

// MaxName is the longest name, in characters.
const MaxName = 32

var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// ValidName reports whether name is a check's name: lowercase letters,
// digits and dashes, not starting with a dash, at most MaxName long.
func ValidName(name string) bool { return len(name) <= MaxName && namePattern.MatchString(name) }

// TakesArgs reports whether command takes arguments: whether it has
// {args}.
func TakesArgs(command string) bool { return strings.Contains(command, Args) }

// ErrQuotedArgs means a command has {args} inside quotes, backticks or
// after a backslash, where the quoted arguments would end up quoted
// twice or open a quote of their own.
var ErrQuotedArgs = errors.New("{args} is inside quotes")

// ValidateCommand reports whether command can be saved as a check's:
// every {args} in it stands outside quotes, so each argument it gets
// stays one word.
func ValidateCommand(command string) error {
	for _, quoted := range argsAt(command) {
		if quoted {
			return ErrQuotedArgs
		}
	}
	return nil
}

// argsAt says, for each {args} in command in order, whether it stands
// inside single or double quotes, backticks, or right after a backslash.
// Backticks count as quotes: inside them, a backtick in an argument
// would end the substitution. An unclosed quote runs to the end.
func argsAt(command string) []bool {
	var out []bool
	var quote byte // ', " or `, 0 outside quotes
	for i := 0; i < len(command); i++ {
		c := command[i]
		if strings.HasPrefix(command[i:], Args) {
			out = append(out, quote != 0)
		}
		switch {
		case quote == '\'':
			if c == '\'' {
				quote = 0
			}
		case c == '\\':
			if strings.HasPrefix(command[i+1:], Args) {
				out = append(out, true)
				i += len(Args)
				continue
			}
			i++ // the escaped character, in or out of double quotes
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"' || c == '`':
			quote = c
		}
	}
	return out
}

// MaxArgs bounds the arguments of a run, in bytes all told.
const MaxArgs = 16 << 10

// Expand is c's command for a run with args: each {args} becomes the
// arguments, each one quoted so it adds no shell syntax, or nothing
// when there are none. A check without {args} refuses arguments.
func Expand(c Check, args []string) (string, error) {
	if !TakesArgs(c.Command) {
		if len(args) > 0 {
			return "", fmt.Errorf("Check %s takes no arguments: its command has no %s. Run it without them.", c.Name, Args)
		}
		return c.Command, nil
	}
	if err := ValidateCommand(c.Command); err != nil {
		return "", fmt.Errorf("Check %s can't take arguments: %s in its command is inside quotes. Fix it in the repo's settings.", c.Name, Args)
	}
	size := 0
	quoted := make([]string, len(args))
	for i, a := range args {
		if strings.ContainsRune(a, 0) || !utf8.ValidString(a) {
			return "", fmt.Errorf("Argument %d of check %s isn't text.", i+1, c.Name)
		}
		size += len(a)
		quoted[i] = shellx.Quote(a)
	}
	if size > MaxArgs {
		return "", fmt.Errorf("The arguments of check %s are over %d KiB.", c.Name, MaxArgs>>10)
	}
	return strings.ReplaceAll(c.Command, Args, strings.Join(quoted, " ")), nil
}

// Find is the check named name among checks.
func Find(checks []Check, name string) (Check, bool) {
	for _, c := range checks {
		if c.Name == name {
			return c, true
		}
	}
	return Check{}, false
}
