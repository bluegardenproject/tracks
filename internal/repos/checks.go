package repos

import (
	"errors"
	"fmt"
	"strings"

	"github.com/bluegardenproject/tracks/internal/check"
	"github.com/bluegardenproject/tracks/internal/store"
)

// CheckField is the FieldError field of check i's field: name or
// command.
func CheckField(i int, field string) string { return fmt.Sprintf("checks.%d.%s", i, field) }

// checkChecks normalizes r's checks and reports the first problem.
func checkChecks(r store.Repo) (store.Repo, error) {
	if len(r.Checks) == 0 {
		r.Checks = nil
		return r, nil
	}
	checks := make([]store.Check, len(r.Checks))
	names := map[string]bool{}
	for i, c := range r.Checks {
		c.Name, c.Command = strings.TrimSpace(c.Name), strings.TrimSpace(c.Command)
		if !check.ValidName(c.Name) {
			return r, &FieldError{CheckField(i, "name"), fmt.Sprintf(
				"Enter a name of up to %d lowercase letters, digits and dashes, such as test or lint-ts.", check.MaxName)}
		}
		if names[c.Name] {
			return r, &FieldError{CheckField(i, "name"), "Another check of this repo has this name."}
		}
		names[c.Name] = true
		if !printable(c.Command, maxCommand) {
			return r, &FieldError{CheckField(i, "command"), "Enter the command that runs the check, on one line; chain steps with &&."}
		}
		if err := check.ValidateCommand(c.Command); errors.Is(err, check.ErrQuotedArgs) {
			return r, &FieldError{CheckField(i, "command"), check.Args + " can't be inside quotes or backticks: Tracks quotes each argument itself."}
		}
		checks[i] = c
	}
	r.Checks = checks
	return r, nil
}
