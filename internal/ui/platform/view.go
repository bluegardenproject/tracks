package platform

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/bluegardenproject/tracks/internal/termtext"
	"github.com/bluegardenproject/tracks/internal/theme"
	"github.com/bluegardenproject/tracks/internal/ui/widget"
)

// What a click on a target does.
const (
	targetCollect = iota
	// targetCollectSignals is Collect messages under Signals, for
	// @github's events: its notice shows there.
	targetCollectSignals
	targetRelayStation
	targetSolve
	targetTrain
	targetSide
	// targetOpenPR and targetOpenWatching open a PR with open comments,
	// or a watched one, in the browser.
	targetOpenPR
	targetOpenWatching
)

// target is a clickable span of the pane: row y, columns x0 to x1.
type target struct {
	y, x0, x1 int
	kind      int
	index     int // a PR's for targetSolve and targetOpenPR, a watched PR's for targetOpenWatching, a train's for targetTrain, a side track's for targetSide
}

// item is a clickable line of a frame's body: its row, the pane's
// column it starts at (0 for the usual 3: the frame's border and padding,
// and the line's own leading space), its width, and what it does. A
// whole item spans the frame's inside, borders apart.
type item struct {
	row, from, width, kind, index int
	whole                         bool
}

// frame is where a frame is in the pane, rows top to bottom, and the
// furthest it scrolls.
type frame struct {
	top, bottom, max int
}

// screen is the pane's lines, its clickable things and its frames.
type screen struct {
	lines   []string
	targets []target
	frames  [frameCount]frame
}

// layout is the pane: Grand Central over Trains over Signals, each
// scrolled to its offset.
func (m Model) layout() screen {
	var s screen
	if m.width < 6 || m.height < 4 {
		return s
	}
	add := func(f int, title string, blocks []block, pinned []string, h int) {
		top := len(s.lines)
		if h < 2 {
			return
		}
		body, items, limit := m.fit(blocks, pinned, h-2, m.scroll[f])
		s.frames[f] = frame{top: top, bottom: top + h, max: limit}
		s.lines = append(s.lines, widget.BorderTitledFrame(m.palette, title, body, m.width, h, theme.BorderDefault)...)
		for _, it := range items {
			// The frame's border and padding take two columns, and a
			// clickable line starts one in.
			x0 := 3
			if it.from > 0 {
				x0 = it.from
			}
			x1 := min(x0+it.width, m.width-2)
			if it.whole {
				x0, x1 = 1, m.width-1
			}
			s.targets = append(s.targets, target{y: top + 1 + it.row, x0: x0, x1: x1, kind: it.kind, index: it.index})
		}
	}
	grand, trains, signals := frameHeights(m.height)
	title, blocks, pinned := m.grandCentral()
	add(frameGrandCentral, title, blocks, pinned, grand)
	blocks, pinned = m.trainsBody()
	add(frameTrains, "Trains", blocks, pinned, trains)
	blocks, pinned = m.signalsBody()
	add(frameSignals, "Signals", blocks, pinned, signals)
	return s
}

// item is a list item's name, as the Station shows a track's.
func (m Model) item(text string) string {
	return lipgloss.NewStyle().Foreground(m.palette.Color(theme.TableTextDefault)).Render(text)
}

// attentionText is text that asks to be seen.
func (m Model) attentionText(text string) string {
	return lipgloss.NewStyle().Foreground(m.palette.Color(theme.TextAccentAttention)).Render(text)
}

func (m Model) mutedText(text string) string {
	return lipgloss.NewStyle().Foreground(m.palette.Color(theme.TextMuted)).Render(text)
}

// muted is text in muted colour, wrapped to width.
func (m Model) muted(text string, width int) []string {
	return strings.Split(lipgloss.NewStyle().Foreground(m.palette.Color(theme.TextMuted)).Width(max(1, width)).Render(termtext.Multiline(text)), "\n")
}

// cutTo is s, sanitized and cut to width cells with an ellipsis.
func cutTo(s string, width int) string {
	return widget.Cut(termtext.SingleLine(s), width)
}
