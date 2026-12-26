package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/bluegardenproject/tracks/internal/termtext"
	"github.com/bluegardenproject/tracks/internal/theme"
	"github.com/bluegardenproject/tracks/internal/ui/widget"
	"github.com/bluegardenproject/tracks/packages/protocol"
	"github.com/charmbracelet/x/ansi"
)

const (
	textFieldRunes  = 4096      // characters typed into a text field
	textFieldBytes  = 8192      // its size once encoded
	urlFieldBytes   = 2048      // Core's limit for a URL
	fieldsJSONBytes = 32 << 10  // all values together, well inside Core's 64 KiB request
	fieldSlack      = 256       // room beyond a limit, so a cut paste is told from a padded one
	descLines       = 2         // lines a field's description may take
	unsetLabel      = "Not set" // an optional choice nobody made
)

// workflowField is one input of a workflow action.
type workflowField struct {
	key      string
	label    string // key as shown: never the raw text of a key that isn't plain
	desc     string
	kind     string
	required bool
	options  []string
	unsetOK  bool // an optional choice without a default may be put back to unset
	sel      int  // the chosen option, -1 for none
	in       textinput.Model
	invalid  bool // the declaration can't be honoured
}

// workflowFields is a form for a workflow action's inputs: text and URL
// lines, booleans and choices, in the order of their keys. It draws the
// body only. The owner handles Enter, Esc, buttons and the frame.
type workflowFields struct {
	fields []*workflowField
	focus  int
	offset int
	note   string // why the field at flag needs attention
	flag   int    // -1 for none

	width, height int
	rows          []fieldRow
}

// fieldRow is one line of the form: a gap (field -1), a field's label
// (line 0), a line of its description or its value.
type fieldRow struct {
	field int
	line  int
	value bool
}

func newWorkflowFields(inputs map[string]protocol.PluginInput) *workflowFields {
	f := &workflowFields{flag: -1}
	keys := make([]string, 0, len(inputs))
	for key := range inputs {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		f.fields = append(f.fields, newWorkflowField(key, inputs[key]))
	}
	f.setFocus(0)
	return f
}

func newWorkflowField(key string, spec protocol.PluginInput) *workflowField {
	w := &workflowField{key: key, desc: termtext.SingleLine(spec.Description), kind: spec.Type,
		required: !spec.Optional, sel: -1}
	w.invalid = termtext.SingleLine(key) != key || key == ""
	w.label = key
	if w.invalid {
		w.label = "<invalid>"
	}
	switch spec.Type {
	case "text", "url":
		w.invalid = w.invalid || len(spec.Choices) > 0 || spec.Default != ""
		limit, hint := textFieldRunes, "Type or paste"
		if spec.Type == "url" {
			limit, hint = urlFieldBytes, "https://"
		}
		w.in = widget.NewInput(limit+fieldSlack, hint)
	case "boolean":
		w.invalid = w.invalid || len(spec.Choices) > 0 || spec.Default != ""
		w.options = []string{"false", "true"}
		w.unsetOK = spec.Optional
	case "choice":
		w.options = spec.Choices
		w.invalid = w.invalid || len(spec.Choices) < 2
		for i, c := range spec.Choices {
			w.invalid = w.invalid || strings.TrimSpace(c) == "" || termtext.SingleLine(c) != c || slices.Index(spec.Choices, c) != i
		}
		if spec.Default != "" {
			w.sel = slices.Index(spec.Choices, spec.Default)
			w.invalid = w.invalid || w.sel < 0
		}
		w.unsetOK = spec.Optional && spec.Default == ""
	default:
		w.invalid = true
	}
	return w
}

func (w *workflowField) typed() bool { return w.kind == "text" || w.kind == "url" }

func (w *workflowField) usable() bool { return !w.invalid }

// step moves a choice or boolean by dir and reports whether it moved. From
// nothing, the first press picks the first option going forward and the
// last going back.
func (w *workflowField) step(dir int) bool {
	if !w.usable() || w.typed() {
		return false
	}
	n, base := len(w.options), 0
	if w.unsetOK {
		n, base = n+1, 1
	}
	if w.sel < 0 && !w.unsetOK {
		if dir > 0 {
			w.sel = 0
		} else {
			w.sel = len(w.options) - 1
		}
		return true
	}
	i := (w.sel + base + dir + n) % n
	w.sel = i - base
	return true
}

func (f *workflowFields) setFocus(i int) {
	if len(f.fields) == 0 {
		return
	}
	i = min(max(i, 0), len(f.fields)-1)
	for j, w := range f.fields {
		if w.typed() && j != i {
			w.in.Blur()
		}
	}
	f.focus = i
	if w := f.fields[i]; w.typed() && w.usable() {
		w.in.Focus()
	}
}

func (f *workflowFields) move(dir int) {
	if n := len(f.fields); n > 1 {
		f.setFocus((f.focus + dir + n) % n)
	}
}

func (f *workflowFields) touch(i int) {
	if f.flag == i {
		f.flag, f.note = -1, ""
	}
}

func (f *workflowFields) update(msg tea.Msg) tea.Cmd {
	if len(f.fields) == 0 {
		return nil
	}
	w := f.fields[f.focus]
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch k.String() {
		case "tab", "down":
			f.move(1)
			return nil
		case "shift+tab", "up":
			f.move(-1)
			return nil
		case "left", "right", "space", " ":
			if !w.typed() {
				dir := 1
				if k.String() == "left" {
					dir = -1
				}
				if w.step(dir) {
					f.touch(f.focus)
				}
				return nil
			}
		}
	}
	if c, ok := msg.(tea.ClipboardMsg); ok {
		msg = tea.PasteMsg{Content: c.Content}
	}
	return f.edit(w, msg)
}

func (f *workflowFields) edit(w *workflowField, msg tea.Msg) tea.Cmd {
	if !w.typed() || !w.usable() {
		return nil
	}
	before := w.in.Value()
	var cmd tea.Cmd
	w.in, cmd = widget.UpdateInput(w.in, msg)
	if w.in.Value() != before {
		f.touch(f.focus)
	}
	return cmd
}

// values returns what was entered, left out where nothing was. The first
// field that can't be sent takes the focus and is marked; the error names
// the input, never its value.
func (f *workflowFields) values() (map[string]string, error) {
	out := make(map[string]string, len(f.fields))
	for i, w := range f.fields {
		v, ok, note := w.value()
		if note != "" {
			f.setFocus(i)
			f.flag, f.note = i, note
			return nil, fmt.Errorf("input %s: %s", w.label, note)
		}
		if ok {
			out[w.key] = v
		}
	}
	f.flag, f.note = -1, ""
	if b, err := json.Marshal(out); err != nil || len(b) > fieldsJSONBytes {
		return nil, errors.New("inputs are too large to send together")
	}
	return out, nil
}

// value is the field's value, whether to send it, and what's wrong when
// it can't be sent.
func (w *workflowField) value() (string, bool, string) {
	if w.invalid {
		return "", false, "can't be filled in here"
	}
	if !w.typed() {
		if w.sel < 0 {
			if w.required {
				return "", false, "needs a choice"
			}
			return "", false, ""
		}
		return w.options[w.sel], true, ""
	}
	raw := w.in.Value()
	if utf8.RuneCountInString(raw) >= w.in.CharLimit {
		return "", false, "is too long"
	}
	v := strings.TrimSpace(raw)
	if v == "" {
		if w.required {
			return "", false, "is required"
		}
		return "", false, ""
	}
	limit := textFieldBytes
	if w.kind == "url" {
		limit = urlFieldBytes
	}
	if len(v) > limit || w.kind == "text" && utf8.RuneCountInString(v) > textFieldRunes {
		return "", false, "is too long"
	}
	for _, r := range v {
		if unicode.IsControl(r) {
			return "", false, "has a control character"
		}
	}
	if w.kind == "url" && !validURL(v) {
		return "", false, "needs an http or https URL"
	}
	return v, true, ""
}

func validURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	return (scheme == "http" || scheme == "https") && u.Hostname() != "" && u.User == nil && !strings.ContainsAny(raw, " \\")
}

// layout lists the rows of every field at width and scrolls so the
// focused one shows within height.
func (f *workflowFields) layout(width, height int) {
	f.width, f.height = width, height
	f.rows = f.rows[:0]
	first, last := 0, 0
	for i, w := range f.fields {
		if i > 0 {
			f.rows = append(f.rows, fieldRow{field: -1})
		}
		if i == f.focus {
			first = len(f.rows)
		}
		f.rows = append(f.rows, fieldRow{field: i})
		for n := range wrapDesc(w.desc, width) {
			f.rows = append(f.rows, fieldRow{field: i, line: n + 1})
		}
		f.rows = append(f.rows, fieldRow{field: i, value: true})
		if i == f.focus {
			last = len(f.rows) - 1
		}
	}
	switch {
	case last-first+1 > height:
		f.offset = last - height + 1
	case first < f.offset:
		f.offset = first
	case last >= f.offset+height:
		f.offset = last - height + 1
	}
	f.offset = min(max(f.offset, 0), max(0, len(f.rows)-height))
}

func wrapDesc(desc string, width int) []string {
	if desc == "" || width <= 0 {
		return nil
	}
	lines := strings.Split(ansi.Wrap(desc, width, ""), "\n")
	if len(lines) > descLines {
		lines = append(lines[:descLines-1], strings.Join(lines[descLines-1:], " "))
	}
	return lines
}

func (f *workflowFields) view(width, height int) []string {
	if width <= 0 || height <= 0 {
		return nil
	}
	out := make([]string, height)
	if len(f.fields) == 0 {
		for y := range out {
			out[y] = strings.Repeat(" ", width)
		}
		out[0] = fg(theme.TextMuted, pad(widget.Cut("No inputs", width), width))
		return out
	}
	f.layout(width, height)
	cw := width
	if len(f.rows) > height && width >= 4 {
		cw = width - 1
		f.layout(cw, height)
	}
	f.width = cw
	clipped := cw < width
	for y := range out {
		i := f.offset + y
		line := ""
		if i < len(f.rows) {
			line = f.draw(f.rows[i], cw)
		}
		if pad := cw - lipgloss.Width(line); pad > 0 {
			line += strings.Repeat(" ", pad)
		}
		if clipped {
			mark := " "
			if y == 0 && f.offset > 0 {
				mark = "↑"
			} else if y == height-1 && f.offset+height < len(f.rows) {
				mark = "↓"
			}
			line += fg(theme.TextMuted, mark)
		}
		out[y] = line
	}
	return out
}

func (f *workflowFields) draw(r fieldRow, width int) string {
	if r.field < 0 {
		return ""
	}
	w := f.fields[r.field]
	switch {
	case r.value:
		return f.drawValue(w, r.field == f.focus, width)
	case r.line == 0:
		return f.drawLabel(r.field, w, r.field == f.focus, width)
	}
	return fg(theme.TextMuted, widget.Cut(wrapDesc(w.desc, width)[r.line-1], width))
}

func (f *workflowFields) drawLabel(i int, w *workflowField, focused bool, width int) string {
	mark, color := "  ", theme.TextDefault
	if focused {
		mark, color = "› ", theme.TextAccent
	}
	if f.flag == i {
		color = theme.StateDangerText
	}
	label := widget.Cut(w.label, max(1, width-2))
	line := fg(color, mark) + lipgloss.NewStyle().Bold(focused).Foreground(palette.Color(color)).Render(label)
	switch {
	case f.flag == i:
		line += fg(theme.StateDangerText, " · "+strings.TrimPrefix(f.note, "is "))
	case w.invalid:
		line += fg(theme.StateDangerText, " · unsupported")
	case w.required:
		line += fg(theme.StateWarningText, " *")
	default:
		line += fg(theme.TextFaint, " (optional)")
	}
	return ansi.Truncate(line, width, "…")
}

func (f *workflowFields) drawValue(w *workflowField, focused bool, width int) string {
	border := theme.BorderDefault
	if focused {
		border = theme.BorderFocus
	}
	if w.typed() && w.usable() {
		inner := max(1, width-2)
		if width < 3 {
			w.in.SetWidth(max(1, width-1))
			return widget.InputText(palette, w.in, width)
		}
		w.in.SetWidth(max(1, inner-1))
		return widget.Input(palette, w.in, inner, border)
	}
	bg := lipgloss.NewStyle().Background(palette.Color(theme.InputBg))
	text, color := w.shown(), theme.TextDefault
	if w.sel < 0 {
		color = theme.TextFaint
	} else if !focused {
		color = theme.TextMuted
	}
	arrow := func(s string) string { return lipgloss.NewStyle().Foreground(palette.Color(border)).Render(s) }
	if width < 5 || w.invalid {
		cut := widget.Cut(text, width)
		return bg.Foreground(palette.Color(color)).Render(cut + strings.Repeat(" ", max(0, width-lipgloss.Width(cut))))
	}
	cut := widget.Cut(text, width-4)
	gap := strings.Repeat(" ", max(0, width-4-lipgloss.Width(cut)))
	return arrow("‹") + bg.Render(" ") + bg.Foreground(palette.Color(color)).Render(cut+gap) + bg.Render(" ") + arrow("›")
}

// shown is what a choice or boolean shows.
func (w *workflowField) shown() string {
	switch {
	case w.invalid:
		return "Unsupported input"
	case w.sel >= 0:
		return w.options[w.sel]
	case w.required:
		return "Choose…"
	}
	return unsetLabel
}

// click acts on a click at x, y within the last viewed rectangle: it
// focuses the field there, and on a choice or boolean moves it back on
// the left arrow and forward elsewhere.
func (f *workflowFields) click(x, y int) {
	if len(f.fields) == 0 || f.width <= 0 || x < 0 || y < 0 || x >= f.width || y >= f.height {
		return
	}
	i := f.offset + y
	if i >= len(f.rows) || f.rows[i].field < 0 {
		return
	}
	r := f.rows[i]
	f.setFocus(r.field)
	w := f.fields[r.field]
	if !r.value || w.typed() {
		return
	}
	dir := 1
	if f.width >= 5 && x < 2 {
		dir = -1
	}
	if w.step(dir) {
		f.touch(r.field)
	}
}
