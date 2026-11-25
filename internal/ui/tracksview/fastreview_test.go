package tracksview

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/internal/theme"
	"github.com/bluegardenproject/tracks/internal/ui/widget"
)

func TestFastReview(t *testing.T) {
	var links []string
	m := New(Config{Version: "test", Theme: theme.Default(), FastReview: func(link string, progress func(string)) (string, error) {
		links = append(links, link)
		progress("Reading the pull request's title from GitHub…")
		return "[Fast Review] Fix the cache", nil
	}})
	m = update(m, tea.WindowSizeMsg{Width: 120, Height: 40}, tracksMsg{tracks: demoTracks(3)})
	if !m.fastShown() {
		t.Fatal("no Fast Track frame in a 120×40 window")
	}

	m = settle(m, tea.PasteMsg{Content: " https://github.com/acme/web/pull/42\n"})
	if !m.station.fast.Focused() || m.station.fast.Value() != "https://github.com/acme/web/pull/42" {
		t.Fatalf("a paste on Station: focused %v, value %q", m.station.fast.Focused(), m.station.fast.Value())
	}
	m = settle(m, tea.KeyPressMsg{Code: 'j', Text: "j"})
	if m.station.selected != 0 || m.station.fast.Value() != "https://github.com/acme/web/pull/42j" {
		t.Errorf("j with the input focused: selected %d, value %q", m.station.selected, m.station.fast.Value())
	}
	m = settle(m, tea.KeyPressMsg{Code: tea.KeyBackspace})
	m = settle(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(links) != 1 || links[0] != "https://github.com/acme/web/pull/42" {
		t.Errorf("Enter opened %q", links)
	}
	if m.station.fast.Focused() || m.station.fast.Value() != "" || m.station.notice.text != "Opened [Fast Review] Fix the cache." {
		t.Errorf("after Enter: focused %v, value %q, notice %q", m.station.fast.Focused(), m.station.fast.Value(), m.station.notice.text)
	}

	m = settle(m, tea.KeyPressMsg{Code: 'f'})
	if !m.station.fast.Focused() {
		t.Error("f didn't focus the input")
	}
	if m = settle(m, tea.KeyPressMsg{Code: tea.KeyEscape}); m.station.fast.Focused() {
		t.Error("Esc didn't leave the input")
	}
	p := m.panes()
	if m = settle(m, tea.MouseClickMsg{X: p.detailsX + 4, Y: m.contentTop() + 2, Button: tea.MouseLeft}); !m.station.fast.Focused() {
		t.Error("a click on the input didn't focus it")
	}
	if m = settle(m, tea.MouseClickMsg{X: 10, Y: m.stationTop(), Button: tea.MouseLeft}); m.station.fast.Focused() {
		t.Error("a click on the list didn't leave the input")
	}

	inputW, _ := fastBoxes(p.detailsWidth - 4)
	button := tea.MouseClickMsg{X: p.detailsX + 2 + inputW + widget.ButtonGap + 1, Y: m.contentTop() + 2, Button: tea.MouseLeft}
	if m = settle(m, button); len(links) != 1 {
		t.Errorf("Review without a link opened %q", links)
	}
	m = settle(m, tea.PasteMsg{Content: "https://github.com/acme/web/pull/43"})
	if m = settle(m, button); len(links) != 2 || links[1] != "https://github.com/acme/web/pull/43" {
		t.Errorf("the Review button opened %q", links)
	}
}

func TestFastReviewWithoutDaemon(t *testing.T) {
	m := update(New(Config{Version: "test", Theme: theme.Default()}), tea.WindowSizeMsg{Width: 120, Height: 40},
		tracksMsg{tracks: demoTracks(3)})
	if m = settle(m, tea.PasteMsg{Content: "https://github.com/acme/web/pull/42"}); m.station.fast.Focused() {
		t.Error("a paste focused Fast Review without a daemon to open it")
	}
}

func TestFastWork(t *testing.T) {
	opened := 0
	m := New(Config{Version: "test", Theme: theme.Default(), FastWork: func() error { opened++; return nil }})
	m = update(m, tea.WindowSizeMsg{Width: 120, Height: 40}, tracksMsg{tracks: demoTracks(3)})
	out := escapes.ReplaceAllString(m.View().Content, "")
	for _, want := range []string{"Fast Review", "Fast Work", fastWorkLabel} {
		if !strings.Contains(out, want) {
			t.Errorf("the Fast Track frame lacks %q", want)
		}
	}
	p := m.panes()
	click := func(x, y int) { m = settle(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}) }
	click(p.detailsX+2+widget.Button{Label: fastWorkLabel}.Width()+3, m.contentTop()+1+fastWorkRow)
	if opened != 0 {
		t.Error("a click beside the button opened the form")
	}
	click(p.detailsX+4, m.contentTop()+1)
	if opened != 0 {
		t.Error("a click on the heading opened the form")
	}
	click(p.detailsX+4, m.contentTop()+1+fastWorkRow)
	if opened != 1 {
		t.Errorf("a click on the button opened the form %d times, want 1", opened)
	}
}

func TestFastReviewClipboardPasteRequiresFocus(t *testing.T) {
	m := New(Config{Version: "test", Theme: theme.Default(), FastReview: func(string, func(string)) (string, error) {
		return "ok", nil
	}})
	m = update(m, tea.WindowSizeMsg{Width: 120, Height: 40}, tracksMsg{tracks: demoTracks(3)})
	// Unfocused clipboard message must not focus or populate Fast Review.
	m = settle(m, tea.ClipboardMsg{Content: "https://github.com/acme/web/pull/1"})
	if m.station.fast.Focused() || m.station.fast.Value() != "" {
		t.Fatalf("unfocused clipboard paste touched Fast Review: focused=%v value=%q", m.station.fast.Focused(), m.station.fast.Value())
	}
	m = settle(m, tea.KeyPressMsg{Code: 'f'}, tea.ClipboardMsg{Content: " https://github.com/acme/web/pull/99 \n"})
	if m.station.fast.Value() != "https://github.com/acme/web/pull/99" {
		t.Errorf("focused clipboard paste = %q, want trimmed PR URL", m.station.fast.Value())
	}

	// Format-only (e.g. BiDi) input disables the Review button and Enter is a no-op.
	opened := 0
	m2 := New(Config{Version: "test", Theme: theme.Default(), FastReview: func(string, func(string)) (string, error) {
		opened++
		return "ok", nil
	}})
	m2 = update(m2, tea.WindowSizeMsg{Width: 120, Height: 40}, tracksMsg{tracks: demoTracks(3)})
	m2.station.fast.Focus()
	m2.station.fast.SetValue("\u202e")
	if !m2.fastButton().Disabled {
		t.Error("fastButton should be disabled for BiDi-only input")
	}
	m2 = settle(m2, tea.KeyPressMsg{Code: tea.KeyEnter})
	if opened != 0 {
		t.Errorf("Enter opened %d reviews for BiDi-only input, want 0", opened)
	}
}
