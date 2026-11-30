package platform

import "strconv"

// The frames, top to bottom, which scroll each on its own.
const (
	frameGrandCentral = iota
	frameTrains
	frameSignals
	frameCount
)

// block is what a frame scrolls by, a train, a side track or a PR: its
// lines, and its clickable items, their rows counted from its first.
type block struct {
	lines []string
	items []item
}

// frameHeights are the heights of Grand Central, Trains and Signals in a
// pane h rows high: a quarter each for Trains and Signals, at least the
// two rows of a frame's border, and the rest for Grand Central. A pane
// under 6 rows, too small for three, leaves Signals out.
func frameHeights(h int) (grand, trains, signals int) {
	if h < 6 {
		return max(0, h-2), min(h, 2), 0
	}
	trains, signals = max(2, h/4), max(2, h/4)
	return h - trains - signals, trains, signals
}

// indicators says whether a frame with rows rows inside has room for the
// lines that say how many blocks it hides.
func indicators(rows int) bool { return rows >= 3 }

// maxOffset is the furthest a frame with rows rows inside scrolls
// blocks: the first block from which the rest fit, under the line that
// says how many are above. The last block always shows.
func maxOffset(blocks []block, rows int) int {
	if len(blocks) == 0 || rows <= 0 {
		return 0
	}
	rest := 0
	for o := len(blocks) - 1; o >= 0; o-- {
		rest += len(blocks[o].lines)
		room := rows
		if o > 0 && indicators(rows) {
			room--
		}
		if rest > room {
			return min(o+1, len(blocks)-1)
		}
	}
	return 0
}

// fit is what a frame with rows rows inside shows of blocks, scrolled
// to offset, with pinned lines, such as a notice, under them: its body
// and its items. A dim line above and below says how many blocks are
// hidden there; a block that doesn't fit whole is hidden, unless it's
// the only one that would show: then it's cut. limit is the furthest the frame
// scrolls.
func (m Model) fit(blocks []block, pinned []string, rows, offset int) (body []string, items []item, limit int) {
	pinned = pinned[:min(len(pinned), rows/2)]
	rows -= len(pinned)
	limit = maxOffset(blocks, rows)
	offset = min(max(0, offset), limit)
	show := indicators(rows)
	if offset > 0 && show {
		body = append(body, m.mutedText("↑ "+strconv.Itoa(offset)+" more"))
	}
	rest := blocks[offset:]
	total := 0
	for _, b := range rest {
		total += len(b.lines)
	}
	room := rows - len(body)
	if total > room && show && len(rest) > 1 {
		room--
	}
	shown := 0
	for _, b := range rest {
		n := len(b.lines)
		if n > room {
			if shown > 0 {
				break
			}
			// Too tall for the frame: cut, its hidden rows unclickable.
			n = max(0, room)
		}
		for _, it := range b.items {
			if it.row < n {
				it.row += len(body)
				items = append(items, it)
			}
		}
		body = append(body, b.lines[:n]...)
		room -= n
		shown++
		if n < len(b.lines) {
			break
		}
	}
	if hidden := len(rest) - shown; hidden > 0 && show {
		body = append(body, m.mutedText("↓ "+strconv.Itoa(hidden)+" more"))
	}
	return append(body, pinned...), items, limit
}
