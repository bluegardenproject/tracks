package tracksview

import (
	"charm.land/lipgloss/v2"
	"github.com/bluegardenproject/tracks/internal/theme"
)

// onFold reports whether the selection is on a fold line.
func (m Model) onFold() bool {
	_, ok := m.selectedFold()
	return ok
}

// foldName draws fold line f, at most width cells, across the row.
func (m Model) foldName(f foldLine, width int, selected bool, fill lipgloss.Style) string {
	style := fill.Foreground(m.palette.Color(theme.TableTextMuted))
	if selected {
		style = fill.Foreground(m.palette.Color(theme.TableTextDefault)).Bold(true)
	}
	return style.Render(pad(cut(f.text(), width), width))
}

// foldDetails is what the details show for the selected fold line: the
// track it folds, and the fold line as drawn.
func (m Model) foldDetails(f foldLine, width int) []string {
	name := f.main
	for _, t := range m.station.tracks {
		if t.ID == f.main {
			name = t.Shown()
		}
	}
	return []string{
		m.fg(theme.TextDefault).Bold(true).Render(cut("Side tracks of "+name, width)),
		m.fg(theme.TextMuted).Render(cut(f.text(), width)),
	}
}
