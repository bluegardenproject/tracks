package tracksview

import (
	"cmp"
	"fmt"
	"slices"

	"charm.land/lipgloss/v2"
	"github.com/bluegardenproject/tracks/internal/termtext"
	"github.com/bluegardenproject/tracks/internal/theme"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/ui/source"
)

// group puts each side track right after its main track, side tracks
// among themselves oldest first, and marks them Under. A side track
// whose main track isn't listed with it (filtered out, archived, gone)
// keeps its place, on its own.
func group(tracks []source.Track) []source.Track {
	at := make(map[string]int, len(tracks))
	for i, t := range tracks {
		if t.ID != "" {
			at[t.ID] = i
		}
	}
	under := func(t source.Track) bool {
		if t.Side == "" || t.ParentID == "" || t.ParentID == t.ID {
			return false
		}
		i, ok := at[t.ParentID]
		return ok && tracks[i].Side == "" && tracks[i].Archived == t.Archived
	}
	sides := map[string][]source.Track{}
	for _, t := range tracks {
		if under(t) {
			t.Under = true
			sides[t.ParentID] = append(sides[t.ParentID], t)
		}
	}
	out := make([]source.Track, 0, len(tracks))
	for _, t := range tracks {
		if under(t) {
			continue
		}
		t.Under = false
		out = append(out, t)
		s := sides[t.ID]
		if t.ID == "" || len(s) == 0 {
			continue
		}
		slices.SortStableFunc(s, func(a, b source.Track) int {
			return cmp.Or(a.Created.Compare(b.Created), cmp.Compare(a.ID, b.ID))
		})
		out = append(out, s...)
	}
	return out
}

// sidePrefix goes before a side track's name under its main track.
const (
	sideCorner = "└ "
	sidePrefix = "side: "
)

// shownInList is t's name as the list shows it.
func shownInList(t source.Track) string {
	shown := termtext.SingleLine(t.Shown())
	if t.Under {
		return sideCorner + sidePrefix + shown
	}
	return shown
}

// sideName draws side track t's name under its main track, at most
// width cells: the corner and prefix stay, the name is cut.
func (m Model) sideName(t source.Track, width int, selected bool, fill lipgloss.Style) string {
	lead := lipgloss.Width(sideCorner + sidePrefix)
	muted := fill.Foreground(m.palette.Color(theme.TableTextMuted))
	if width <= lead {
		return muted.Render(cut(shownInList(t), width))
	}
	name := fill.Foreground(m.palette.Color(theme.TableTextDefault)).Bold(selected)
	return muted.Render(sideCorner+sidePrefix) + name.Render(cut(termtext.SingleLine(t.Shown()), width-lead))
}

// row is a line of Station's list: a track, or the fold line under a
// main track with side tracks.
type row struct {
	track source.Track // zero on a fold line
	fold  *foldLine
}

// foldLine is the line under a main track that folds its side tracks.
// The counts are of all its side tracks in the list, shown or not.
type foldLine struct {
	main string // the main track's ID
	// sides counts its side tracks; attending, those in each of
	// attention's statuses, by ID.
	sides     int
	attending map[string]int
	unfolded  bool
}

// attention are the statuses that keep a side track in the list while
// its main track's are folded, in the order the fold line counts them.
var attention = []track.Status{track.Active, track.ActionRequired, track.Error, track.Exited}

const (
	foldedMark   = "▸ "
	unfoldedMark = "▾ "
)

// text is the fold line as the list shows it.
func (f foldLine) text() string {
	if f.unfolded {
		return unfoldedMark + "hide side tracks"
	}
	out := foldedMark + plural(f.sides, "side track")
	for _, s := range attention {
		if n := f.attending[s.ID]; n > 0 {
			out += fmt.Sprintf(" · %d %s", n, s.Label)
		}
	}
	return out
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// needsAttention says side track t shows even while its main track's
// side tracks are folded.
func needsAttention(t source.Track) bool {
	return slices.ContainsFunc(attention, func(s track.Status) bool { return s.ID == t.Status.ID })
}

// rows are the lines of grouped's list: each main track with side
// tracks gets a fold line after it. Folded, only its side tracks that
// are active or need attention (see attention) stay; unfolded, all of them. An archived
// main track has no fold line.
func rows(grouped []source.Track) []row {
	counts := map[string]*foldLine{}
	for i, t := range grouped {
		if t.Under || t.ID == "" || t.Archived {
			continue
		}
		var f *foldLine
		for _, s := range grouped[i+1:] {
			if !s.Under {
				break
			}
			if f == nil {
				f = &foldLine{main: t.ID, unfolded: t.Unfolded, attending: map[string]int{}}
			}
			f.sides++
			if needsAttention(s) {
				f.attending[s.Status.ID]++
			}
		}
		if f != nil {
			counts[t.ID] = f
		}
	}
	out := make([]row, 0, len(grouped)+len(counts))
	for _, t := range grouped {
		if t.Under {
			if f := counts[t.ParentID]; f != nil && !f.unfolded && !needsAttention(t) {
				continue
			}
		}
		out = append(out, row{track: t})
		if f := counts[t.ID]; f != nil {
			out = append(out, row{fold: f})
		}
	}
	return out
}

// rowKey names a row so a reload can find it again: a track by its ID,
// a fold line by its main track's.
type rowKey struct {
	id   string
	fold bool
}

func (r row) key() rowKey {
	if r.fold != nil {
		return rowKey{r.fold.main, true}
	}
	return rowKey{id: r.track.ID}
}

// keep is the index in rows of the row that stands for was after a
// reload, which was at index. parent is the main track's ID when was is
// a side track, else "". A side track that's hidden now stands for its
// main track's fold line, a fold line that's gone for its main track;
// a row that's gone otherwise stays at its index, within rows.
func keep(rows []row, was rowKey, parent string, index int) int {
	candidates := []rowKey{was}
	if parent != "" {
		candidates = append(candidates, rowKey{parent, true}, rowKey{id: parent})
	}
	if was.fold {
		candidates = append(candidates, rowKey{id: was.id})
	}
	for _, k := range candidates {
		if k.id == "" {
			continue
		}
		if i := slices.IndexFunc(rows, func(r row) bool { return r.key() == k }); i >= 0 {
			return i
		}
	}
	return max(0, min(index, len(rows)-1))
}
