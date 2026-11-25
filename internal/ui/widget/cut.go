package widget

import (
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"
)

// Cut shortens s to at most width terminal cells, ending with an
// ellipsis when it doesn't fit.
func Cut(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= width {
		return s
	}
	if width == 1 {
		return "…"
	}
	return ansi.Truncate(s, width, "…")
}

// CutLeft shortens s from the left to at most width terminal cells,
// starting with an ellipsis when it doesn't fit.
func CutLeft(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= width {
		return s
	}
	if width == 1 {
		return "…"
	}
	var starts []int
	for pos, state, rest := 0, -1, s; rest != ""; {
		var cluster string
		cluster, rest, _, state = uniseg.FirstGraphemeClusterInString(rest, state)
		starts = append(starts, pos)
		pos += len(cluster)
	}
	keep := len(s)
	for i := len(starts) - 1; i >= 0; i-- {
		if lipgloss.Width(s[starts[i]:]) > width-1 {
			break
		}
		keep = starts[i]
	}
	return "…" + s[keep:]
}
