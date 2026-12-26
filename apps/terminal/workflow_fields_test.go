package main

import (
	"fmt"
	"strings"
	"testing"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/bluegardenproject/tracks/packages/protocol"
	"github.com/charmbracelet/x/ansi"
)

func press(f *workflowFields, codes ...rune) {
	for _, c := range codes {
		f.update(tea.KeyPressMsg{Code: c})
	}
}

func plain(lines []string) string { return ansi.Strip(strings.Join(lines, "\n")) }

func shape(t *testing.T, f *workflowFields, w, h int) []string {
	t.Helper()
	lines := f.view(w, h)
	if len(lines) != h {
		t.Fatalf("%dx%d: %d lines", w, h, len(lines))
	}
	for _, l := range lines {
		if got := lipgloss.Width(l); got > w {
			t.Fatalf("%dx%d: line of %d cells: %q", w, h, got, ansi.Strip(l))
		}
		if strings.Contains(l, "\n") {
			t.Fatalf("%dx%d: multi-line row %q", w, h, l)
		}
	}
	return lines
}

func mixed() map[string]protocol.PluginInput {
	return map[string]protocol.PluginInput{
		"note":    {Type: "text", Description: "Free text", Optional: true},
		"mode":    {Type: "choice", Description: "How to run", Choices: []string{"fast", "safe", "slow"}, Default: "safe"},
		"verbose": {Type: "boolean", Description: "Chatty output", Optional: true},
		"approve": {Type: "boolean", Description: "Allow pushing"},
		"pick":    {Type: "choice", Description: "Pick one", Choices: []string{"a", "b"}},
		"link":    {Type: "url", Description: "Pull request"},
	}
}

func TestShortURLFits(t *testing.T) {
	f := newWorkflowFields(map[string]protocol.PluginInput{"url": {Type: "url", Description: "Pull request to review"}})
	f.update(tea.PasteMsg{Content: "https://example.org/pull/1"})
	for _, h := range []int{4, 5, 12} {
		out := plain(shape(t, f, 32, h))
		for _, want := range []string{"url", "Pull request to review", "https://example.org/pull/1"} {
			if !strings.Contains(out, want) {
				t.Fatalf("height %d: missing %q in\n%s", h, want, out)
			}
		}
	}
	got, err := f.values()
	if err != nil || len(got) != 1 || got["url"] != "https://example.org/pull/1" {
		t.Fatalf("values: %v %v", got, err)
	}
}

func TestFieldOrderIsByKey(t *testing.T) {
	f := newWorkflowFields(mixed())
	var keys []string
	for _, w := range f.fields {
		keys = append(keys, w.key)
	}
	if strings.Join(keys, ",") != "approve,link,mode,note,pick,verbose" {
		t.Fatalf("order: %v", keys)
	}
}

func TestKeyboardFocus(t *testing.T) {
	f := newWorkflowFields(mixed())
	if f.focus != 0 || !f.fields[0].usable() {
		t.Fatal("first field not focused")
	}
	press(f, tea.KeyTab)
	press(f, tea.KeyDown)
	if f.focus != 2 {
		t.Fatalf("focus %d", f.focus)
	}
	f.update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	press(f, tea.KeyUp)
	if f.focus != 0 {
		t.Fatalf("focus %d after going back", f.focus)
	}
	f.update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	if f.focus != len(f.fields)-1 {
		t.Fatalf("focus did not wrap: %d", f.focus)
	}
	press(f, tea.KeyTab)
	if f.focus != 0 {
		t.Fatalf("focus did not wrap forward: %d", f.focus)
	}
	linkAt := 1
	press(f, tea.KeyTab)
	if f.focus != linkAt || !f.fields[linkAt].in.Focused() || f.fields[3].in.Focused() {
		t.Fatal("only the focused input takes the cursor")
	}
	f.update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if f.fields[linkAt].in.Value() != "x" {
		t.Fatal("typing didn't reach the focused input")
	}
	press(f, tea.KeyTab, tea.KeyTab)
	f.update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	if f.fields[linkAt].in.Value() != "x" || f.fields[3].in.Value() != "y" {
		t.Fatal("typing went to the wrong input")
	}
}

func TestChoiceAndBooleanNeedDeliberateSelection(t *testing.T) {
	f := newWorkflowFields(map[string]protocol.PluginInput{
		"approve": {Type: "boolean", Description: "Allow pushing"},
		"pick":    {Type: "choice", Description: "Pick one", Choices: []string{"a", "b", "c"}},
	})
	if _, err := f.values(); err == nil || !strings.Contains(err.Error(), "approve") || f.focus != 0 {
		t.Fatalf("an unchosen boolean passed: %v (focus %d)", err, f.focus)
	}
	if !strings.Contains(plain(f.view(40, 8)), "Choose…") {
		t.Fatal("unchosen state not shown")
	}
	press(f, tea.KeyRight)
	if got := f.fields[0].options[f.fields[0].sel]; got != "false" {
		t.Fatalf("first press from nothing picked %q, want the safe first option", got)
	}
	press(f, tea.KeyRight)
	f.update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	if f.fields[0].options[f.fields[0].sel] != "false" {
		t.Fatalf("space/right did not cycle: %d", f.fields[0].sel)
	}
	press(f, tea.KeyLeft)
	if f.fields[0].options[f.fields[0].sel] != "true" {
		t.Fatalf("left did not cycle back: %d", f.fields[0].sel)
	}
	if _, err := f.values(); err == nil || !strings.Contains(err.Error(), "pick") || f.focus != 1 {
		t.Fatalf("an unchosen choice passed: %v", err)
	}
	press(f, tea.KeyLeft)
	if got := f.fields[1].options[f.fields[1].sel]; got != "c" {
		t.Fatalf("left from nothing picked %q, want the last", got)
	}
	press(f, tea.KeyRight)
	press(f, tea.KeyRight)
	got, err := f.values()
	if err != nil || got["approve"] != "true" || got["pick"] != "b" || len(got) != 2 {
		t.Fatalf("values: %v %v", got, err)
	}
}

func TestDefaultsAndOptionalOmission(t *testing.T) {
	f := newWorkflowFields(mixed())
	if _, err := f.values(); err == nil {
		t.Fatal("required fields were left out")
	}
	f.setFocus(0)
	press(f, tea.KeyRight)
	f.setFocus(1)
	f.update(tea.PasteMsg{Content: "  http://host.example/x  "})
	f.setFocus(4)
	press(f, tea.KeyRight)
	got, err := f.values()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"approve": "false", "link": "http://host.example/x", "mode": "safe", "pick": "a"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("values %v, want %v (optional left out, default kept)", got, want)
	}

	f.setFocus(5)
	press(f, tea.KeyRight, tea.KeyRight)
	if got, _ := f.values(); got["verbose"] != "true" {
		t.Fatalf("optional boolean: %v", got)
	}
	press(f, tea.KeyRight)
	if got, _ := f.values(); got["verbose"] != "" {
		t.Fatalf("optional boolean can't be put back to unset: %v", got)
	}
	f.setFocus(2)
	press(f, tea.KeyRight, tea.KeyRight, tea.KeyRight)
	if got, _ := f.values(); got["mode"] != "safe" {
		t.Fatalf("a defaulted choice must stay set while cycling: %v", got)
	}
}

func TestInvalidValuesAreRejectedWithoutLeaking(t *testing.T) {
	secret := "s3cr3t-token"
	cases := map[string]struct{ typ, value string }{
		"credentials": {"url", "https://user:" + secret + "@example.org/pull/1"},
		"scheme":      {"url", "ftp://example.org/" + secret},
		"space":       {"url", "https://example.org/a b" + secret},
		"no host":     {"url", "https:///" + secret},
		"too long":    {"url", "https://example.org/" + secret + strings.Repeat("é", 1500)},
		"text long":   {"text", strings.Repeat("界", 3000)},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := newWorkflowFields(map[string]protocol.PluginInput{"x": {Type: c.typ, Description: "d"}})
			f.update(tea.PasteMsg{Content: c.value})
			got, err := f.values()
			if err == nil || got != nil {
				t.Fatalf("accepted: %v", got)
			}
			if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), c.value) {
				t.Fatalf("error leaks the value: %v", err)
			}
			if out := plain(f.view(40, 6)); !strings.Contains(out, " · ") || f.flag != 0 {
				t.Fatalf("field not marked:\n%s", out)
			}
			f.update(tea.KeyPressMsg{Code: tea.KeyBackspace})
			if f.flag != -1 {
				t.Fatal("mark survived an edit")
			}
		})
	}
	f := newWorkflowFields(map[string]protocol.PluginInput{"x": {Type: "text", Description: "d"}})
	f.update(tea.PasteMsg{Content: "   \t  "})
	if _, err := f.values(); err == nil || !strings.Contains(err.Error(), "x") {
		t.Fatalf("blank text: %v", err)
	}
	f.update(tea.PasteMsg{Content: "line one\nline two"})
	if got, err := f.values(); err != nil || strings.Contains(got["x"], "\n") {
		t.Fatalf("a paste made a multi-line value: %q %v", got["x"], err)
	}
}

func TestTotalSizeFitsOneRequest(t *testing.T) {
	in := map[string]protocol.PluginInput{}
	for i := range 12 {
		in[fmt.Sprintf("t%02d", i)] = protocol.PluginInput{Type: "text", Description: "d"}
	}
	f := newWorkflowFields(in)
	for i := range f.fields {
		f.setFocus(i)
		f.update(tea.PasteMsg{Content: strings.Repeat("<", textFieldRunes)})
	}
	if got, err := f.values(); err == nil || got != nil || strings.Contains(err.Error(), "<<") {
		t.Fatalf("an oversized request passed: %v", err)
	}
}

func TestUnsupportedDeclarationsAreNeverSent(t *testing.T) {
	for name, spec := range map[string]protocol.PluginInput{
		"type":        {Type: "number", Description: "d", Optional: true},
		"one choice":  {Type: "choice", Description: "d", Choices: []string{"a"}, Optional: true},
		"bad default": {Type: "choice", Description: "d", Choices: []string{"a", "b"}, Default: "c", Optional: true},
		"escape":      {Type: "choice", Description: "d", Choices: []string{"a", "b\x1b[31m"}, Optional: true},
		"dupes":       {Type: "choice", Description: "d", Choices: []string{"a", "a"}, Optional: true},
		"text choice": {Type: "text", Description: "d", Choices: []string{"a", "b"}, Optional: true},
		"bool dflt":   {Type: "boolean", Description: "d", Default: "true", Optional: true},
		"url choice":  {Type: "url", Description: "d", Default: "https://example.org", Optional: true},
	} {
		t.Run(name, func(t *testing.T) {
			f := newWorkflowFields(map[string]protocol.PluginInput{"x": spec})
			f.update(tea.PasteMsg{Content: "https://example.org"})
			press(f, tea.KeyRight)
			if _, err := f.values(); err == nil {
				t.Fatal("sent an input this form can't show")
			}
			out := shape(t, f, 40, 5)
			if shown := plain(out); strings.Contains(shown, "\x1b") || !strings.Contains(shown, "Unsupported input") || strings.ContainsAny(shown, "‹[") {
				t.Fatalf("an unsupported input must be inert:\n%s", shown)
			}
			if f.fields[0].typed() && f.fields[0].in.Focused() {
				t.Fatal("an unsupported input took the cursor")
			}
		})
	}
}

func TestPlainKeysOnly(t *testing.T) {
	raw := "bad\x1b]0;owned\x07\nkey"
	f := newWorkflowFields(map[string]protocol.PluginInput{raw: {Type: "text", Description: "d", Optional: true}})
	_, err := f.values()
	out := strings.Join(shape(t, f, 40, 5), "\n")
	if err == nil || strings.ContainsAny(err.Error()+out, "\x07\r") || strings.Contains(err.Error(), "owned") ||
		strings.Contains(ansi.Strip(out), "owned") || strings.Contains(ansi.Strip(out), "\n\n\n") {
		t.Fatalf("raw key reached output: %q / %q", err, out)
	}
}

func TestUnsupportedFieldKeepsMark(t *testing.T) {
	f := newWorkflowFields(map[string]protocol.PluginInput{
		"a": {Type: "choice", Description: "d", Choices: []string{"x"}},
		"b": {Type: "text", Description: "d"},
	})
	if _, err := f.values(); err == nil || f.flag != 0 {
		t.Fatalf("flag %d err %v", f.flag, err)
	}
	press(f, tea.KeyRight)
	shape(t, f, 40, 8)
	f.click(5, 2)
	if f.focus != 0 || f.flag != 0 {
		t.Fatal("a key that changed nothing cleared the mark")
	}
}

func TestPasteGoesToTheFocusedInputOnly(t *testing.T) {
	f := newWorkflowFields(map[string]protocol.PluginInput{
		"a": {Type: "url", Description: "first"},
		"b": {Type: "boolean", Description: "second"},
		"c": {Type: "text", Description: "third"},
	})
	f.update(tea.PasteMsg{Content: "https://example.org/1"})
	f.update(tea.ClipboardMsg{Content: "/more"})
	if v := f.fields[0].in.Value(); v != "https://example.org/1/more" {
		t.Fatalf("paste: %q", v)
	}
	f.setFocus(1)
	f.update(tea.PasteMsg{Content: "true"})
	if f.fields[1].sel != -1 || f.fields[2].in.Value() != "" || f.fields[0].in.Value() != "https://example.org/1/more" {
		t.Fatal("a paste reached a field that doesn't take text")
	}
	f.setFocus(2)
	cmd := f.update(tea.KeyPressMsg{Code: 'v', Mod: tea.ModCtrl})
	if cmd == nil {
		t.Fatal("Ctrl+V does not ask for the clipboard")
	}
}

func TestMouse(t *testing.T) {
	f := newWorkflowFields(map[string]protocol.PluginInput{
		"a": {Type: "text", Description: "first", Optional: true},
		"b": {Type: "choice", Description: "second", Choices: []string{"x", "y", "z"}},
		"c": {Type: "url", Description: "third"},
	})
	lines := plain(shape(t, f, 40, 12))
	row := func(s string) int {
		for y, l := range strings.Split(lines, "\n") {
			if strings.Contains(l, s) {
				return y
			}
		}
		t.Fatalf("no row with %q in\n%s", s, lines)
		return -1
	}
	valueB := row("Choose…")
	f.click(20, valueB)
	if f.focus != 1 || f.fields[1].sel != 0 {
		t.Fatalf("click on a choice: focus %d, sel %d", f.focus, f.fields[1].sel)
	}
	f.click(20, valueB)
	f.click(0, valueB)
	if f.fields[1].sel != 0 {
		t.Fatalf("right then left: %d", f.fields[1].sel)
	}
	f.click(1, valueB)
	if f.fields[1].sel != 2 {
		t.Fatalf("left arrow wrapped to %d", f.fields[1].sel)
	}
	f.click(5, row("third"))
	if f.focus != 2 || !f.fields[2].in.Focused() || f.fields[1].sel != 2 {
		t.Fatal("a click on a description must only focus")
	}
	shape(t, f, 40, 12)
	f.click(3, row("first")+1)
	if f.focus != 0 || !f.fields[0].in.Focused() || f.fields[2].in.Focused() {
		t.Fatal("click on a text value did not focus it")
	}
	for _, p := range [][2]int{{-1, 0}, {0, -1}, {40, 0}, {0, 12}, {5, 11}, {5, 3}} {
		f.click(p[0], p[1])
	}
	if f.fields[1].sel != 2 {
		t.Fatal("a click outside a value changed a choice")
	}

	empty := newWorkflowFields(nil)
	empty.click(0, 0)
	fresh := newWorkflowFields(mixed())
	fresh.click(1, 1)
}

func TestSizes(t *testing.T) {
	long := "A very long description 界🙂 " + strings.Repeat("e\u0301界 ", 40)
	in := mixed()
	in["éö界🙂"+strings.Repeat("k", 80)] = protocol.PluginInput{Type: "text", Description: long}
	in["zz"] = protocol.PluginInput{Type: "choice", Description: long, Choices: []string{strings.Repeat("界", 60), "b"}}
	for _, w := range []int{1, 2, 3, 4, 5, 8, 20, 32, 120} {
		for _, h := range []int{1, 2, 3, 4, 8, 40} {
			t.Run(fmt.Sprintf("%dx%d", w, h), func(t *testing.T) {
				f := newWorkflowFields(in)
				f.update(tea.PasteMsg{Content: "界🙂e\u0301" + strings.Repeat("x", 300)})
				for range len(f.fields) + 1 {
					shape(t, f, w, h)
					shown := false
					for _, r := range f.rows[f.offset:min(len(f.rows), f.offset+h)] {
						shown = shown || r.value && r.field == f.focus
					}
					if !shown {
						t.Fatalf("focused value not visible: focus %d offset %d", f.focus, f.offset)
					}
					f.update(tea.PasteMsg{Content: "界🙂e\u0301" + strings.Repeat("x", 300)})
					press(f, tea.KeyTab)
				}
			})
		}
	}
	if f := newWorkflowFields(in); f.view(0, 5) != nil || f.view(5, 0) != nil || f.view(-1, -1) != nil {
		t.Fatal("empty rectangle drew something")
	}
}

func TestFocusStaysVisibleWhileScrolling(t *testing.T) {
	in := map[string]protocol.PluginInput{}
	for i := range 9 {
		in[fmt.Sprintf("f%d", i)] = protocol.PluginInput{Type: "text", Description: fmt.Sprintf("desc %d", i)}
	}
	f := newWorkflowFields(in)
	for _, h := range []int{1, 2, 3, 4, 7} {
		f = newWorkflowFields(in)
		for i := range 9 {
			f.fields[f.focus].in.SetValue(fmt.Sprintf("value-%d", i))
			out := plain(shape(t, f, 30, h))
			if !strings.Contains(out, fmt.Sprintf("value-%d", i)) {
				t.Fatalf("h=%d field %d: focused value scrolled away:\n%s", h, i, out)
			}
			if h >= 3 && !strings.Contains(out, fmt.Sprintf("f%d", i)) {
				t.Fatalf("h=%d field %d: focused label scrolled away:\n%s", h, i, out)
			}
			press(f, tea.KeyTab)
		}
	}
	f = newWorkflowFields(in)
	out := plain(shape(t, f, 30, 4))
	if !strings.Contains(out, "↓") || strings.Contains(out, "↑") {
		t.Fatalf("top of the form:\n%s", out)
	}
	f.setFocus(8)
	out = plain(shape(t, f, 30, 4))
	if strings.Contains(out, "↓") || !strings.Contains(out, "↑") {
		t.Fatalf("bottom of the form:\n%s", out)
	}
	for i := range 9 {
		f.fields[i].in.SetValue(fmt.Sprintf("v%d", i))
	}
	for i := range 9 {
		f.setFocus(i)
		found := false
		for y, l := range strings.Split(plain(shape(t, f, 30, 5)), "\n") {
			if strings.Contains(l, fmt.Sprintf("[v%d ", i)) {
				found = true
				f.setFocus((i + 1) % 9)
				f.click(3, y)
				if f.focus != i {
					t.Fatalf("click on the value of field %d focused %d", i, f.focus)
				}
			}
		}
		if !found {
			t.Fatalf("value of field %d not shown", i)
		}
	}
	f.setFocus(0)
	view := plain(shape(t, f, 30, 7))
	rows := strings.Split(view, "\n")
	for y, l := range rows {
		if strings.Contains(l, "desc 1") {
			f.click(2, y)
		}
	}
	if f.focus != 1 {
		t.Fatalf("click mapped after scrolling: focus %d", f.focus)
	}
}

func TestResizeKeepsFocusAndValue(t *testing.T) {
	f := newWorkflowFields(map[string]protocol.PluginInput{
		"a": {Type: "url", Description: strings.Repeat("long description ", 12)},
		"b": {Type: "text", Description: "b"},
	})
	f.setFocus(1)
	f.update(tea.PasteMsg{Content: "界🙂 " + strings.Repeat("long ", 30)})
	for _, sz := range [][2]int{{120, 20}, {32, 4}, {10, 2}, {120, 20}, {32, 3}} {
		shape(t, f, sz[0], sz[1])
		if f.focus != 1 || !strings.HasPrefix(f.fields[1].in.Value(), "界🙂 long") {
			t.Fatalf("%v: focus %d value %q", sz, f.focus, f.fields[1].in.Value())
		}
	}
	if got, err := f.values(); err == nil || got != nil {
		t.Fatal("the empty required URL was skipped")
	}
}

func TestZeroFields(t *testing.T) {
	for _, f := range []*workflowFields{newWorkflowFields(nil), newWorkflowFields(map[string]protocol.PluginInput{})} {
		if cmd := f.update(tea.KeyPressMsg{Code: tea.KeyTab}); cmd != nil {
			t.Fatal("zero fields reacted")
		}
		f.update(tea.PasteMsg{Content: "x"})
		f.click(0, 0)
		got, err := f.values()
		if err != nil || got == nil || len(got) != 0 {
			t.Fatalf("zero fields: %v %v", got, err)
		}
		for _, h := range []int{1, 3} {
			lines := shape(t, f, 20, h)
			if out := plain(lines); !strings.Contains(out, "No inputs") {
				t.Fatalf("zero fields view:\n%s", out)
			}
			for _, l := range lines {
				if lipgloss.Width(l) != 20 {
					t.Fatalf("row of %d cells, want 20", lipgloss.Width(l))
				}
			}
		}
	}
}

func TestDescriptionsAreSanitized(t *testing.T) {
	f := newWorkflowFields(map[string]protocol.PluginInput{
		"x": {Type: "text", Description: "safe\x1b]0;title\x07 text\nsecond\rline"},
	})
	out := strings.Join(shape(t, f, 40, 6), "\n")
	if strings.ContainsAny(ansi.Strip(out), "\x07\r\x1b") || strings.Contains(out, "]0;title") {
		t.Fatalf("escape sequence reached the screen: %q", out)
	}
}

func TestOversizedPasteIsRefusedNotCut(t *testing.T) {
	for name, c := range map[string]struct {
		typ   string
		value string
	}{
		"url ascii":  {"url", "https://example.org/" + strings.Repeat("a", urlFieldBytes)},
		"text ascii": {"text", strings.Repeat("a", textFieldRunes+500)},
		"text runes": {"text", strings.Repeat("a", textFieldRunes+1)},
		"url padded": {"url", " \n " + "https://example.org/" + strings.Repeat("a", urlFieldBytes-20+fieldSlack)},
		"text pad":   {"text", strings.Repeat(" ", fieldSlack) + strings.Repeat("a", textFieldRunes)},
		"text huge":  {"text", " " + strings.Repeat("a", 1<<20)},
	} {
		t.Run(name, func(t *testing.T) {
			f := newWorkflowFields(map[string]protocol.PluginInput{"x": {Type: c.typ, Description: "d"}})
			f.update(tea.PasteMsg{Content: c.value})
			if got, err := f.values(); err == nil || got != nil {
				t.Fatalf("a value over the limit was cut and sent: %d bytes", len(got["x"]))
			}
		})
	}
	f := newWorkflowFields(map[string]protocol.PluginInput{"x": {Type: "text", Description: "d"}})
	f.update(tea.PasteMsg{Content: strings.Repeat("a", textFieldRunes)})
	if got, err := f.values(); err != nil || len(got["x"]) != textFieldRunes {
		t.Fatalf("a value at the limit: %v", err)
	}
	f.in(t, "x").SetValue("")
	f.update(tea.PasteMsg{Content: "  " + strings.Repeat("a", textFieldRunes) + "  "})
	if got, err := f.values(); err != nil || len(got["x"]) != textFieldRunes {
		t.Fatalf("a padded value at the limit: %v", err)
	}
}

func (f *workflowFields) in(t *testing.T, key string) *textinput.Model {
	t.Helper()
	for _, w := range f.fields {
		if w.key == key {
			return &w.in
		}
	}
	t.Fatalf("no field %q", key)
	return nil
}

func TestChoiceWithBlankOptionIsUnsupported(t *testing.T) {
	f := newWorkflowFields(map[string]protocol.PluginInput{"x": {Type: "choice", Description: "d", Choices: []string{" ", "b"}, Optional: true}})
	if _, err := f.values(); err == nil {
		t.Fatal("a blank choice was offered")
	}
}

func TestCursorHasACell(t *testing.T) {
	f := newWorkflowFields(map[string]protocol.PluginInput{"x": {Type: "text", Description: "d"}})
	f.update(tea.PasteMsg{Content: strings.Repeat("x", 100)})
	shape(t, f, 20, 4)
	if f.fields[0].in.Width() != 17 {
		t.Fatalf("input width %d leaves no cell for the cursor in a box of 18", f.fields[0].in.Width())
	}
}
