package platform

import (
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/internal/theme"
	"github.com/bluegardenproject/tracks/internal/track"
)

func TestFrameHeights(t *testing.T) {
	for h, want := range map[int][3]int{
		4: {2, 2, 0}, 5: {3, 2, 0}, 6: {2, 2, 2}, 7: {3, 2, 2}, 8: {4, 2, 2}, 11: {7, 2, 2},
		12: {6, 3, 3}, 15: {9, 3, 3}, 20: {10, 5, 5}, 21: {11, 5, 5}, 40: {20, 10, 10},
	} {
		if g, tr, s := frameHeights(h); [3]int{g, tr, s} != want {
			t.Errorf("frameHeights(%d) = %d %d %d, want %v", h, g, tr, s, want)
		}
	}
}

// Grand Central, Trains and Signals stack in the pane, half, a quarter
// and a quarter; a tiny pane keeps the two at the top.
func TestThreeFrames(t *testing.T) {
	m := update(t, New(Config{Theme: theme.Default()}), tea.WindowSizeMsg{Width: 26, Height: 21}, loadedMsg{})
	lines := strings.Split(view(m), "\n")
	if len(lines) != 21 || !strings.HasPrefix(lines[0], "╭─ Grand Central") || !strings.HasPrefix(lines[11], "╭─ Trains") ||
		!strings.HasPrefix(lines[16], "╭─ Signals") || !strings.HasPrefix(lines[20], "╰") {
		t.Errorf("want Grand Central in rows 0-10, Trains 11-15, Signals 16-20:\n%s", view(m))
	}
	tiny := update(t, m, tea.WindowSizeMsg{Width: 26, Height: 5})
	if lines := strings.Split(view(tiny), "\n"); len(lines) != 5 || !strings.HasPrefix(lines[3], "╭─ Trains") || strings.Contains(view(tiny), "Signals") {
		t.Errorf("a pane of 5 rows:\n%s", view(tiny))
	}
}

func sides(n int) []Side {
	out := make([]Side, n)
	for i := range out {
		out[i] = Side{ID: strconv.Itoa(i), Name: "side-" + strconv.Itoa(i), Status: track.Active}
	}
	return out
}

func wheel(t *testing.T, m tea.Model, y int, button tea.MouseButton, times int) tea.Model {
	t.Helper()
	for range times {
		m = update(t, m, tea.MouseWheelMsg{X: 4, Y: y, Button: button})
	}
	return m
}

// A frame with more than fits says how many are hidden above and below,
// scrolls with the wheel over it alone, and its clicks follow its rows.
func TestAFrameScrolls(t *testing.T) {
	var opened []string
	// Grand Central has 8 rows inside: 3 side tracks of 2, and the line
	// that says more are below.
	var m tea.Model = update(t, New(Config{Theme: theme.Default(), OpenSide: func(id string) error { opened = append(opened, id); return nil }}),
		tea.WindowSizeMsg{Width: 26, Height: 20}, loadedMsg{sides: sides(6)})
	v := view(m)
	if !strings.Contains(v, "side-2") || strings.Contains(v, "side-3") || !strings.Contains(v, "│ ↓ 3 more") || strings.Contains(v, "↑") {
		t.Fatalf("want side-0 to side-2, and 3 more below:\n%s", v)
	}
	// The wheel over Trains, or Signals, leaves Grand Central.
	if after := view(wheel(t, m, 12, tea.MouseWheelDown, 2)); after != v {
		t.Errorf("the wheel over Trains scrolled Grand Central:\n%s", after)
	}
	m = wheel(t, m, 3, tea.MouseWheelDown, 1)
	v = view(m)
	if strings.Contains(v, "side-0") || !strings.Contains(v, "│ ↑ 1 more") || !strings.Contains(v, "side-3") || !strings.Contains(v, "│ ↓ 2 more") {
		t.Fatalf("a block down: want 1 above, side-1 to side-3, 2 below:\n%s", v)
	}
	m, _ = click(t, m, 4, rowOf(t, m, "side-1"))
	if _, did := click(t, m, 4, rowOf(t, m, "↑ 1 more")); did {
		t.Error("a click on the line above did something")
	}
	if strings.Join(opened, " ") != "1" {
		t.Errorf("a click on side-1's row switched to %v, want 1", opened)
	}
	// Past the end, it stops with the last ones whole.
	m = wheel(t, m, 3, tea.MouseWheelDown, 10)
	v = view(m)
	if !strings.Contains(v, "side-5") || !strings.Contains(v, "│ ↑ 3 more") || strings.Contains(v, "↓") {
		t.Fatalf("scrolled to the end: want side-3 to side-5, 3 above:\n%s", v)
	}
	if up := view(wheel(t, m, 3, tea.MouseWheelUp, 1)); !strings.Contains(up, "│ ↑ 2 more") {
		t.Errorf("a block up from the end: want 2 above at once:\n%s", up)
	}
	// The list shrinks: the offset follows.
	m = update(t, m, loadedMsg{sides: sides(5)})
	if got := m.(Model).scroll[frameGrandCentral]; got != 2 {
		t.Errorf("5 side tracks left: scrolled %d, want 2", got)
	}
	if v := view(update(t, m, loadedMsg{sides: sides(2)})); strings.Contains(v, "↑") || !strings.Contains(v, "side-0") {
		t.Errorf("all of them fit again: want them all, none hidden:\n%s", v)
	}
}

// Trains scroll as Grand Central does, and a notice under them stays in
// sight however far they're scrolled.
func TestTrainsScroll(t *testing.T) {
	var trains []Entry
	for i := range 5 {
		trains = append(trains, Entry{Handle: "reviewer-" + strconv.Itoa(i), Status: track.Active, Held: i == 0})
	}
	// Trains has 8 rows inside.
	var m tea.Model = update(t, New(Config{Theme: theme.Default(), Collect: func() error { return errorString("answer it first") }}),
		tea.WindowSizeMsg{Width: 26, Height: 40}, loadedMsg{trains: trains})
	m, _ = click(t, m, 4, rowOf(t, m, "Collect messages"))
	m = wheel(t, m, rowOf(t, m, "reviewer-0"), tea.MouseWheelDown, 10)
	v := view(m)
	if !strings.Contains(v, "reviewer-4") || strings.Contains(v, "reviewer-0") || !strings.Contains(v, "answer it first") ||
		rowOf(t, m, "answer it first") > rowOf(t, m, "╭─ Signals") {
		t.Errorf("scrolled to the last trains, the notice under them:\n%s", v)
	}
}

type errorString string

func (e errorString) Error() string { return string(e) }

// A lone block too tall for its frame is cut to the frame's rows, none
// kept for a line below that nothing would need.
func TestALoneTallBlockTakesEveryRow(t *testing.T) {
	m := New(Config{Theme: theme.Default()})
	tall := block{lines: []string{"a", "b", "c", "d", "e"}, items: []item{{row: 2, kind: targetTrain}, {row: 3, kind: targetTrain}}}
	body, items, limit := m.fit([]block{tall}, nil, 3, 0)
	if strings.Join(body, "") != "abc" || len(items) != 1 || limit != 0 {
		t.Errorf("fit = %q, %d items, limit %d; want a, b and c, the third row's item alone, no scrolling", body, len(items), limit)
	}
}

// A frame with no rows inside, Trains in a pane of 6 to 11 rows, doesn't
// scroll: an offset built up there would show once the pane grows.
func TestAFrameWithNoRowsDoesntScroll(t *testing.T) {
	var trains []Entry
	for i := range 4 {
		trains = append(trains, Entry{Handle: "reviewer-" + strconv.Itoa(i), Status: track.Active})
	}
	m := update(t, New(Config{Theme: theme.Default()}), tea.WindowSizeMsg{Width: 26, Height: 8}, loadedMsg{trains: trains})
	m = wheel(t, m, 4, tea.MouseWheelDown, 3)
	if got := m.(Model).scroll[frameTrains]; got != 0 {
		t.Fatalf("scrolled %d in a frame with no rows inside, want 0", got)
	}
	if v := view(update(t, m, tea.WindowSizeMsg{Width: 26, Height: 40})); !strings.Contains(v, "reviewer-0") || strings.Contains(v, "↑") {
		t.Errorf("grown, Trains shows from its first:\n%s", v)
	}
}
