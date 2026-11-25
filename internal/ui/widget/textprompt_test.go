package widget

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func typed(p *TextPrompt, keys ...string) {
	for _, k := range keys {
		r := []rune(k)
		p.Key(tea.KeyPressMsg{Code: r[0], Text: k})
	}
}

func TestModelPrompt(t *testing.T) {
	p := NewModelPrompt("Work tracks: model", "opus", "Empty uses the default.")
	if p.Value() != "opus" {
		t.Fatalf("filled with %q; want the model in use", p.Value())
	}
	for range 4 {
		p.Key(tea.KeyPressMsg{Code: tea.KeyBackspace})
	}
	if res, _ := p.Key(tea.KeyPressMsg{Code: tea.KeyEnter}); res != PromptDone || p.Value() != "" {
		t.Errorf("an empty model should be accepted, meaning the default; got %q", p.Value())
	}

	typed(&p, "g", "-", "4")
	p.Paste(tea.PasteMsg{Content: "-neon[context=300k,reasoning_effort=medium]"})
	if p.Value() != "g-4-neon[context=300k,reasoning_effort=medium]" {
		t.Errorf("typed and pasted = %q", p.Value())
	}
	if res, _ := p.Key(tea.KeyPressMsg{Code: tea.KeyEnter}); res != PromptDone {
		t.Error("Enter should accept the typed id")
	}

	typed(&p, " ", "x")
	if res, _ := p.Key(tea.KeyPressMsg{Code: tea.KeyEnter}); res != PromptOpen || p.Problem == "" {
		t.Error("a model id with a space should be refused with a problem")
	}
	orig := readClipboard
	t.Cleanup(func() { readClipboard = orig })
	readClipboard = func() (string, error) { return "claude-opus-4", nil }
	res, cmd := p.Key(tea.KeyPressMsg{Code: 'v', Mod: tea.ModCtrl})
	if res != PromptOpen || cmd == nil {
		t.Fatalf("Ctrl+V = (%v, %v); want PromptOpen and clipboard cmd", res, cmd)
	}
	if msg, ok := cmd().(tea.ClipboardMsg); !ok || msg.Content != "claude-opus-4" {
		t.Fatalf("Ctrl+V cmd = %#v; want ClipboardMsg", msg)
	}
	if res, _ := p.Key(tea.KeyPressMsg{Code: tea.KeyEscape}); res != PromptCanceled {
		t.Error("Esc should cancel")
	}
}
