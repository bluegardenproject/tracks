package tracksview

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/internal/check"
	"github.com/bluegardenproject/tracks/internal/ui/source"
	"github.com/bluegardenproject/tracks/internal/ui/widget"
)

// A check's fields, in display order.
const (
	checkName = iota
	checkCommand
	checkRemove
	checkFieldCount
)

// fieldChecks is where the checks' fields start: past any dev server's,
// whose fields follow fieldServers.
const fieldChecks formField = 1 << 16

// checkInputs are a check's text fields, indexed by field.
var checkInputs = map[int]struct {
	label, desc, key string
	limit            int
	placeholder      string
}{
	checkName: {"Name", "What agents run it by, with tracks check: lowercase letters, digits and dashes.",
		"name", check.MaxName, "test"},
	checkCommand: {"Command", "Runs in the track's worktree, outside the agent's sandbox. " + check.Args +
		" takes the arguments a run is given, each quoted; a command without it takes none.",
		"command", 4096, "pnpm test:unit " + check.Args},
}

// checkForm edits one check of the repo form.
type checkForm struct {
	inputs [checkFieldCount]textinput.Model // only the text fields are used
}

func newCheckForm(c source.Check) checkForm {
	var f checkForm
	for k, in := range checkInputs {
		f.inputs[k] = widget.NewInput(in.limit, in.placeholder)
	}
	f.inputs[checkName].SetValue(c.Name)
	f.inputs[checkCommand].SetValue(c.Command)
	return f
}

func (c checkForm) value(k int) string { return strings.TrimSpace(c.inputs[k].Value()) }

// check is what the form would save.
func (c checkForm) check() source.Check {
	return source.Check{Name: c.value(checkName), Command: c.value(checkCommand)}
}

func (c *checkForm) input(k int) *textinput.Model {
	if _, ok := checkInputs[k]; !ok {
		return nil
	}
	return &c.inputs[k]
}

// checkField is check i's field k.
func checkField(i, k int) formField { return fieldChecks + formField(i*checkFieldCount+k) }

// check returns the check and its field that f is, if it's one.
func (f formField) check() (i, k int, ok bool) {
	if f < fieldChecks {
		return 0, 0, false
	}
	n := int(f - fieldChecks)
	return n / checkFieldCount, n % checkFieldCount, true
}

// checkErrKey is the key check i's field k's errors come under.
func checkErrKey(i, k int) string {
	if k == checkRemove {
		return ""
	}
	return source.CheckField(i, checkInputs[k].key)
}

// checkOrder is what Tab moves through in the checks, Add check last.
func (f repoForm) checkOrder() []formField {
	var order []formField
	for i := range f.checks {
		order = append(order, checkField(i, checkName), checkField(i, checkCommand), checkField(i, checkRemove))
	}
	return append(order, fieldAddCheck)
}

// addCheck adds an empty check below the others, focused.
func (f *repoForm) addCheck() tea.Cmd {
	c := newCheckForm(source.Check{})
	for k := range c.inputs {
		c.inputs[k].SetWidth(f.width)
	}
	f.checks = append(f.checks, c)
	return f.setFocus(checkField(len(f.checks)-1, checkName))
}

// removeCheck drops check i. Errors of the checks are dropped too,
// since their indexes shift.
func (f *repoForm) removeCheck(i int) tea.Cmd {
	f.checks = slices.Delete(f.checks, i, i+1)
	for key := range f.errs {
		if strings.HasPrefix(key, "checks.") {
			delete(f.errs, key)
		}
	}
	if i < len(f.checks) {
		return f.setFocus(checkField(i, checkName))
	}
	return f.setFocus(fieldAddCheck)
}

// checkSections appends each check in a frame of its own. Add check sits
// in a Checks frame until the first check is added, then below the last
// one.
func (m Model) checkSections(lines []string, hits []formHit, width int) ([]string, []formHit) {
	f := m.repos.form
	add := []formButton{{fieldAddCheck, "Add check", widget.ButtonDefault}}
	if len(f.checks) == 0 {
		lines, hits = m.section(lines, hits, "Checks", width, func(lines []string, hits []formHit, _ int) ([]string, []formHit) {
			return m.formButtons(lines, hits, add)
		})
		return append(lines, ""), hits
	}
	for i := range f.checks {
		title := "Check"
		if name := f.checks[i].value(checkName); name != "" {
			title += " · " + name
		}
		lines, hits = m.section(lines, hits, title, width, func(lines []string, hits []formHit, width int) ([]string, []formHit) {
			for _, k := range []int{checkName, checkCommand} {
				in := checkInputs[k]
				lines, hits = m.formInput(lines, hits, checkField(i, k), in.label, in.desc, width)
				lines = append(lines, "")
			}
			return m.formButtons(lines, hits, []formButton{{checkField(i, checkRemove), "Remove check", widget.ButtonDefault}})
		})
		lines = append(lines, "")
	}
	lines, hits = m.formButtons(lines, hits, add)
	return append(lines, ""), hits
}
