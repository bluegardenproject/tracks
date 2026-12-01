package widget

import "testing"

func TestPickerFilter(t *testing.T) {
	p := NewPicker("Model", []PickerItem{{Label: "Default"}, {Label: "gpt-5", Detail: "Codex"}, {Label: "opus"}, {Label: "gpt-4", Detail: "Codex"}}, 0)
	p.Filter = true
	p.Size(80, 20)
	for _, k := range []string{"c", "o", "d", "x", "backspace"} {
		p.Key(k)
	}
	if p.Cursor != 1 {
		t.Fatalf("typing \"cod\" put the cursor on %d; want the first match, 1", p.Cursor)
	}
	p.Key("down")
	if p.Key("enter") != PickerChosen || p.Cursor != 3 {
		t.Errorf("down, enter chose %d; want the next match, 3", p.Cursor)
	}
	if p.Key("j") != PickerOpen || p.query != "codj" {
		t.Errorf("j should type into the filter, got %q", p.query)
	}
	if p.Key("enter") != PickerOpen {
		t.Error("Enter with nothing shown shouldn't choose")
	}

	p.Message, p.Problem = "the model list took too long", true
	if p.Key("enter") != PickerRetry || p.Key("esc") != PickerClosed {
		t.Error("an error message should retry on Enter and close on Esc")
	}
}

func TestPickerEntry(t *testing.T) {
	p := NewPicker("Model", []PickerItem{{Label: "Default"}, {Label: "opus"}, ModelEntry()}, 0)
	p.Filter = true
	p.Size(80, 20)
	p.Key("z")
	if got := p.shown(); len(got) != 1 || got[0] != 2 {
		t.Fatalf("the entry row must stay listed under a filter; shown %v", got)
	}
	p.Key("backspace")
	p.Key("down")
	p.Key("down")
	if p.Key("enter") != PickerOpen || !p.Entering() {
		t.Fatal("Enter on the entry row should open the text entry, not choose")
	}
	if p.Key("enter") != PickerOpen || p.entryProblem == "" {
		t.Error("Enter on an empty entry should refuse it with a problem")
	}
	for _, k := range []string{"g", "space", "-", "4"} {
		p.Key(k)
	}
	p.Paste("-neon[context=300k,\n reasoning_effort=medium]")
	if p.entry != "g-4-neon[context=300k,reasoning_effort=medium]" {
		t.Errorf("entry = %q; want typed keys and the paste with no whitespace", p.entry)
	}
	if p.Key("esc") != PickerOpen || p.Entering() {
		t.Error("Esc should leave the entry, not close the picker")
	}
	p.Key("enter")
	if p.Key("enter") != PickerChosen || p.Value() != p.entry {
		t.Errorf("Enter on a typed entry chose %q; want %q", p.Value(), p.entry)
	}
	p.Cursor = 1
	if p.Value() != "opus" {
		t.Errorf("Value on a listed item = %q; want its label", p.Value())
	}
}
