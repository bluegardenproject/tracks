package widget

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/bluegardenproject/tracks/internal/termtext"
	"github.com/bluegardenproject/tracks/internal/theme"
	"github.com/bluegardenproject/tracks/internal/ui/style"
)

// PromptResult is what a key did to a TextPrompt.
type PromptResult int

const (
	PromptOpen     PromptResult = iota // still typing
	PromptDone                         // Enter: Value is the text
	PromptCanceled                     // Esc
)

const (
	promptWidth   = 60
	promptHeight  = 4
	modelIDLimit  = 120
	modelNoSpaces = "A model id has no spaces."
)

// TextPrompt is a framed line of text to type, drawn over the screen:
// a model id, for the model fields that have no list to choose from.
type TextPrompt struct {
	Title   string
	Problem string
	// Note is the line under the field: what an empty one means.
	Note string
	in   textinput.Model
}

// NewModelPrompt asks for a model id, filled with value; note says what
// an empty one means.
func NewModelPrompt(title, value, note string) TextPrompt {
	in := NewInput(modelIDLimit, "model id")
	in.SetValue(value)
	in.CursorEnd()
	in.Focus()
	return TextPrompt{Title: title, Note: note, in: in}
}

// Value is the text typed.
func (p TextPrompt) Value() string { return strings.TrimSpace(p.in.Value()) }

// Key handles a key press.
func (p *TextPrompt) Key(msg tea.KeyPressMsg) (PromptResult, tea.Cmd) {
	switch msg.String() {
	case "esc":
		return PromptCanceled, nil
	case "enter":
		if strings.ContainsAny(p.Value(), " \t") {
			p.Problem = modelNoSpaces
			return PromptOpen, nil
		}
		return PromptDone, nil
	}
	p.Problem = ""
	var cmd tea.Cmd
	p.in, cmd = UpdateInput(p.in, msg)
	return PromptOpen, cmd
}

// Paste adds pasted text.
func (p *TextPrompt) Paste(msg tea.PasteMsg) {
	p.Problem = ""
	p.in, _ = p.in.Update(msg)
}

// Size is the box's size on a screen of width by height cells.
func (p *TextPrompt) Size(width, height int) (w, h int) {
	w = max(0, min(promptWidth, width-4))
	p.in.SetWidth(max(1, w-7))
	return w, min(height, promptHeight)
}

// View draws the box, w by h cells as Size returned.
func (p TextPrompt) View(pal style.Palette, w, h int) string {
	if w < 10 || h < promptHeight {
		return ""
	}
	bg := lipgloss.NewStyle().Background(pal.Color(theme.OverlayBg))
	border := bg.Foreground(pal.Color(theme.OverlayBorder))
	title := Cut(termtext.SingleLine(p.Title), w-6)
	body := func(s string) string {
		return border.Render("│") + bg.Render(" ") + s + bg.Render(strings.Repeat(" ", max(0, w-3-lipgloss.Width(s)))) + border.Render("│")
	}
	inner := w - 4
	note, color := p.Note, theme.OverlayTextMuted
	if p.Problem != "" {
		note, color = p.Problem, theme.StateDangerText
	}
	return strings.Join([]string{
		border.Render("╭─ " + title + " " + strings.Repeat("─", max(0, w-5-lipgloss.Width(title))) + "╮"),
		body(Input(pal, p.in, max(1, inner-2), theme.BorderFocus)),
		body(bg.Foreground(pal.Color(color)).Render(Cut(termtext.SingleLine(note), inner))),
		border.Render("╰" + strings.Repeat("─", w-2) + "╯"),
	}, "\n")
}
