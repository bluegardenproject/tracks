package widget

import "strings"

// ModelEntry is the model pickers' row for typing a model id of one's
// own: it's used as typed, and added to no list.
func ModelEntry() PickerItem {
	return PickerItem{Label: "Custom…", Detail: "type a model id; not saved to the list", Entry: true, Prompt: "Model id"}
}

// entryKey handles a key while an Entry item's text is typed.
func (p *Picker) entryKey(key string) PickerResult {
	switch r := []rune(key); {
	case key == "esc":
		p.entering, p.entryProblem = false, ""
	case key == "enter":
		if p.entry == "" {
			p.entryProblem = "Nothing typed yet."
			return PickerOpen
		}
		return PickerChosen
	case key == "backspace":
		if e := []rune(p.entry); len(e) > 0 {
			p.entry, p.entryProblem = string(e[:len(e)-1]), ""
		}
	case key == "ctrl+u":
		p.entry, p.entryProblem = "", ""
	case len(r) == 1:
		p.entry, p.entryProblem = p.entry+key, ""
	}
	return PickerOpen
}

// Paste adds pasted text to the entry being typed, without whitespace,
// and reports whether there was one.
func (p *Picker) Paste(text string) bool {
	if !p.entering {
		return false
	}
	p.entry, p.entryProblem = p.entry+strings.Join(strings.Fields(text), ""), ""
	return true
}

// Entering reports whether an Entry item's text is being typed.
func (p Picker) Entering() bool { return p.entering }

// Value is what the cursor's item stands for: its label, or for an
// Entry item the text typed.
func (p Picker) Value() string {
	if p.Cursor < 0 || p.Cursor >= len(p.Items) {
		return ""
	}
	if it := p.Items[p.Cursor]; it.Entry {
		return p.entry
	}
	return p.Items[p.Cursor].Label
}

func (p Picker) prompt() string {
	if p.Cursor >= 0 && p.Cursor < len(p.Items) && p.Items[p.Cursor].Prompt != "" {
		return p.Items[p.Cursor].Prompt
	}
	return "Type it"
}
