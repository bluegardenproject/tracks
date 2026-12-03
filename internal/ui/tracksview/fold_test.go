package tracksview

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/internal/theme"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/ui/source"
)

func sideWith(id string, minute int, main source.Track, st track.Status) source.Track {
	s := sideOf(id, minute, main)
	s.Status = st
	return s
}

// shown names rows as the list draws them: a fold line as its text.
func shown(rs []row) string {
	var out []string
	for _, r := range rs {
		switch {
		case r.fold != nil:
			out = append(out, "["+r.fold.text()+"]")
		case r.track.Under:
			out = append(out, "└"+r.track.ID)
		default:
			out = append(out, r.track.ID)
		}
	}
	return strings.Join(out, " ")
}

func TestRows(t *testing.T) {
	api, docs := listed("api", 0), listed("docs", 20)
	mixed := func(main source.Track) []source.Track {
		return []source.Track{main, docs,
			sideWith("run1", 1, main, track.Active), sideWith("run2", 2, main, track.Active),
			sideWith("ask", 3, main, track.ActionRequired), sideWith("done", 4, main, track.Done),
			sideWith("closed", 5, main, track.Closed), sideWith("failed", 6, main, track.Error)}
	}
	unfolded := api
	unfolded.Unfolded = true
	archived := api
	archived.Archived = true
	archivedSide := sideWith("old", 1, archived, track.Done)
	archivedSide.Archived = true
	for _, c := range []struct {
		name    string
		tracks  []source.Track
		want    string
		hasFold bool
	}{
		{"no side tracks, no fold line", []source.Track{api, docs}, "api docs", false},
		{"folded: the active and the waiting stay, the rest hide, with their counts",
			mixed(api),
			"api [▸ 6 side tracks · 2 active · 1 action required · 1 error] └run1 └run2 └ask └failed docs", true},
		{"unfolded: every side track, under a line that hides them",
			mixed(unfolded),
			"api [▾ hide side tracks] └run1 └run2 └ask └done └closed └failed docs", true},
		{"nothing needs attention: the count alone, no side tracks",
			[]source.Track{api, sideWith("d", 1, api, track.Done), sideWith("g", 2, api, track.Draft), sideWith("c", 3, api, track.Closed), docs},
			"api [▸ 3 side tracks] docs", true},
		{"an agent that exited or failed needs attention, counted by Station's label",
			[]source.Track{api, sideWith("e", 1, api, track.Exited), sideWith("f", 2, api, track.Error), sideWith("f2", 3, api, track.Error),
				sideWith("d", 4, api, track.Done), docs},
			"api [▸ 4 side tracks · 2 error · 1 agent exited] └e └f └f2 docs", true},
		{"one side track", []source.Track{api, sideWith("d", 1, api, track.Done)}, "api [▸ 1 side track]", true},
		{"only waiting", []source.Track{api, sideWith("a", 1, api, track.ActionRequired)},
			"api [▸ 1 side track · 1 action required] └a", true},
		{"a side track whose main track isn't listed has no fold line",
			[]source.Track{docs, sideWith("lost", 1, api, track.Done)}, "docs lost", false},
		{"an archived main track keeps every side track and has no fold line",
			[]source.Track{archived, archivedSide}, "api └old", false},
		{"each main track folds on its own", []source.Track{unfolded, docs, sideWith("a", 1, unfolded, track.Done), sideWith("d", 2, docs, track.Done)},
			"api [▾ hide side tracks] └a docs [▸ 1 side track]", true},
	} {
		got := rows(group(c.tracks))
		if shown(got) != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, shown(got), c.want)
		}
		if has := slices.ContainsFunc(got, func(r row) bool { return r.fold != nil }); has != c.hasFold {
			t.Errorf("%s: fold line = %v, want %v", c.name, has, c.hasFold)
		}
	}
}

func TestFoldLineCountsSideTracksOfTheListOnly(t *testing.T) {
	api := listed("api", 0)
	all := []source.Track{api, sideWith("a", 1, api, track.Active), sideWith("b", 2, api, track.Done)}
	if got := shown(rows(group(all))); got != "api [▸ 2 side tracks · 1 active] └a" {
		t.Errorf("unfiltered: %s", got)
	}
	// A filter that leaves out the done one.
	if got := shown(rows(group(all[:2]))); got != "api [▸ 1 side track · 1 active] └a" {
		t.Errorf("filtered: %s", got)
	}
}

func TestKeep(t *testing.T) {
	api := listed("api", 0)
	folded := rows(group([]source.Track{api, sideWith("s1", 1, api, track.Active), sideWith("s2", 2, api, track.Done), listed("docs", 9)}))
	// api, fold, s1, docs
	if shown(folded) != "api [▸ 2 side tracks · 1 active] └s1 docs" {
		t.Fatal(shown(folded))
	}
	for _, c := range []struct {
		name   string
		rows   []row
		was    rowKey
		parent string
		index  int
		want   int
	}{
		{"the row is still there", folded, rowKey{id: "docs"}, "", 0, 3},
		{"a fold line is still there", folded, rowKey{"api", true}, "", 0, 1},
		{"a hidden side track: its main track's fold line", folded, rowKey{id: "s2"}, "api", 4, 1},
		{"a gone fold line: the main track", folded[:1], rowKey{"api", true}, "", 1, 0},
		{"a gone track: the same index", folded, rowKey{id: "gone"}, "", 2, 2},
		{"a gone track at the end: the last row", folded, rowKey{id: "gone"}, "", 9, 3},
		{"no rows", nil, rowKey{id: "gone"}, "", 3, 0},
	} {
		if got := keep(c.rows, c.was, c.parent, c.index); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
}

type unfoldCall struct {
	id       string
	unfolded bool
}

func foldStation(t *testing.T, calls *[]unfoldCall, failWith error, tracks ...source.Track) Model {
	t.Helper()
	m := New(Config{Version: "test", Theme: theme.Default(), SetUnfolded: func(id string, unfolded bool) error {
		*calls = append(*calls, unfoldCall{id, unfolded})
		return failWith
	}})
	return update(m, tea.WindowSizeMsg{Width: 160, Height: 40}, tracksMsg{tracks: tracks})
}

func manySides() []source.Track {
	api := listed("api", 0)
	api.Number = 1
	return []source.Track{api, listed("docs", 20),
		sideWith("run", 1, api, track.Active), sideWith("done1", 2, api, track.Done), sideWith("done2", 3, api, track.Done)}
}

func TestFoldingInStation(t *testing.T) {
	var calls []unfoldCall
	m := foldStation(t, &calls, nil, manySides()...)
	view := plainView(m)
	if !strings.Contains(view, "▸ 3 side tracks · 1 active") || strings.Contains(view, "done1") || !strings.Contains(view, "side: run") {
		t.Fatalf("folded by default, the active side track showing:\n%s", view)
	}

	m = update(m, tea.KeyPressMsg{Code: tea.KeyDown})
	if !m.onFold() {
		t.Fatal("down from the main track should land on the fold line")
	}
	if view := plainView(m); !strings.Contains(view, "Side tracks of api") {
		t.Errorf("the fold line's details name its main track:\n%s", view)
	}
	for _, key := range []rune{'e', 'o', 'n', 'c', 'r', 'a', 'd'} {
		before := m.station
		m = run(m, tea.KeyPressMsg{Code: key})
		if m.station.asking != nil || m.station.rename != nil || m.station.selected != before.selected || len(calls) > 0 {
			t.Errorf("%q on the fold line did something: %+v, calls %v", key, m.station.asking, calls)
		}
	}
	if hint := plainView(m); !strings.Contains(hint, "Enter fold or unfold side tracks") || strings.Contains(hint, "Enter open") {
		t.Errorf("the fold line's help is the toggle:\n%s", hint)
	}

	m = run(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	view = plainView(m)
	if !strings.Contains(view, "▾ hide side tracks") || !strings.Contains(view, "done1") || !strings.Contains(view, "done2") {
		t.Fatalf("Enter on the fold line unfolds:\n%s", view)
	}
	if !m.onFold() || !slices.Equal(calls, []unfoldCall{{"api", true}}) {
		t.Errorf("selection on fold line = %v, calls %v; want it kept, and api unfolded once", m.onFold(), calls)
	}

	m = run(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if view := plainView(m); strings.Contains(view, "done1") || !strings.Contains(view, "▸ 3 side tracks") {
		t.Errorf("Enter again folds:\n%s", view)
	}
	if !slices.Equal(calls, []unfoldCall{{"api", true}, {"api", false}}) {
		t.Errorf("calls %v", calls)
	}
}

func TestClickingTheFoldLineToggles(t *testing.T) {
	var calls []unfoldCall
	m := foldStation(t, &calls, nil, manySides()...)
	y := m.stationTop() + 1
	m = run(m, tea.MouseClickMsg{X: 10, Y: y, Button: tea.MouseLeft})
	if !m.onFold() || !strings.Contains(plainView(m), "▾ hide side tracks") {
		t.Fatalf("a click on the fold line selects and unfolds it:\n%s", plainView(m))
	}
	m = run(m, tea.MouseClickMsg{X: 10, Y: y, Button: tea.MouseLeft})
	if !strings.Contains(plainView(m), "▸ 3 side tracks") || !slices.Equal(calls, []unfoldCall{{"api", true}, {"api", false}}) {
		t.Errorf("a second click folds it, whatever the double-click window: calls %v", calls)
	}
}

func TestSelectionMovesToTheFoldLineWhenItsSideTrackHides(t *testing.T) {
	var calls []unfoldCall
	tracks := manySides()
	m := foldStation(t, &calls, nil, tracks...)
	m = update(m, tea.KeyPressMsg{Code: tea.KeyDown}, tea.KeyPressMsg{Code: tea.KeyDown})
	if got := selectedID(m); got != "run" {
		t.Fatalf("selected %s, want run", got)
	}
	// It finishes while folded.
	finished := slices.Clone(tracks)
	finished[2].Status = track.Done
	m = update(m, tracksMsg{tracks: finished})
	if !m.onFold() {
		t.Errorf("selected %s after its side track hid, want the fold line", selectedID(m))
	}
	// The last side track goes: the fold line goes, the main track is selected.
	m = update(m, tracksMsg{tracks: finished[:2]})
	if got := selectedID(m); got != "api" {
		t.Errorf("selected %s after the fold line went, want api", got)
	}
}

func TestFoldingKeepsTheFilterFirst(t *testing.T) {
	var calls []unfoldCall
	tracks := manySides()
	m := foldStation(t, &calls, nil, tracks...)
	f := track.Filter{Statuses: []string{"active", "done"}}
	m = update(m, tracksMsg{tracks: tracks[:4], filter: f})
	view := plainView(m)
	if !strings.Contains(view, "▸ 2 side tracks · 1 active") || strings.Contains(view, "done1") {
		t.Errorf("under a filter the fold line counts the side tracks left, folded:\n%s", view)
	}
}

type stubSource []source.Track

func (s stubSource) Tracks(context.Context) ([]source.Track, track.Filter, error) {
	return s, track.Filter{}, nil
}

func TestAFailedToggleSaysSoAndReloadsTheSavedFold(t *testing.T) {
	tracks := manySides()
	m := New(Config{Version: "test", Theme: theme.Default(), Tracks: stubSource(tracks),
		SetUnfolded: func(string, bool) error { return errors.New("daemon down") }})
	m = update(m, tea.WindowSizeMsg{Width: 160, Height: 40}, tracksMsg{tracks: tracks})
	m = update(m, tea.KeyPressMsg{Code: tea.KeyDown})

	next, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = next.(Model)
	if !strings.Contains(plainView(m), "▾ hide side tracks") {
		t.Fatal("the toggle applies at once")
	}
	done, ok := cmd().(doneMsg)
	if !ok || done.err == nil || !strings.Contains(done.err.Error(), "daemon down") || !done.reload {
		t.Fatalf("a failed toggle should say why and reload: %+v", done)
	}
	m = update(m, done)
	if m.station.notice.text == "" || !m.station.notice.err {
		t.Errorf("notice = %+v, want the failure", m.station.notice)
	}
	reloaded := m.loadTracks()().(tracksMsg)
	m = update(m, reloaded)
	if !strings.Contains(plainView(m), "▸ 3 side tracks") || !m.onFold() {
		t.Errorf("after the reload the fold is as saved, folded, with the selection kept:\n%s", plainView(m))
	}
}
