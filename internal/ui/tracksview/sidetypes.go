package tracksview

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/settings"
	"github.com/bluegardenproject/tracks/internal/theme"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/ui/widget"
)

// typeKinds are the types' row in Settings → Tracks: the track types,
// and the side tracks' defaults beside Work.
var typeKinds = []track.Kind{track.Work, settings.SideKind, track.Ask, track.Plan, track.Review, track.Doc}

// followsWork is what the Side tracks' agent says while they follow
// the Work tracks'.
const followsWork = "Same as Work tracks"

// rowTitle is k as the types' row shows it.
func rowTitle(k track.Kind) string {
	if k == settings.SideKind {
		return "Side tracks"
	}
	return kindTitle(k)
}

func (m Model) sideSelected() bool { return m.selectedKind() == settings.SideKind }

// sideFollowsWork reports whether the selected type is the side tracks,
// with no defaults of their own.
func (m Model) sideFollowsWork() bool {
	return m.sideSelected() && m.settings.types.tracks.Get(settings.SideKind) == nil
}

// shownField is field when the section shows it, else the nearest
// shown one above.
func (m Model) shownField(field int) int {
	for f := field; f > typeRow; f-- {
		if m.typeFieldShown(f) {
			return f
		}
	}
	return max(typeRow, min(field, typeRow))
}

// stepField is the field dir (1 or -1) steps from field to, the same
// when there is none.
func (m Model) stepField(field, dir int) int {
	for f := field + dir; f >= typeRow && f <= m.lastTypeField(); f += dir {
		if m.typeFieldShown(f) {
			return f
		}
	}
	return field
}

// allowedAt is the list's selected row, clamped: the models, then Add.
func (m Model) allowedRow() int {
	return min(m.settings.types.allowedAt, len(m.settings.types.tracks.SideModels))
}

// allowedName is one allowed model as the list shows it.
func (m Model) allowedName(a settings.SideModel) string {
	en, ok := agents.ByID(a.Engine)
	if !ok {
		en = agents.Engine{ID: a.Engine, Name: a.Engine}
	}
	if a.Model == "" {
		return en.Name + ", its default model"
	}
	return en.Name + ", " + a.Model
}

// allowedHead is the list's title and what it's for, above its rows.
func (m Model) allowedHead(width int) []string {
	about := "The main track may start a side track on one of these instead of the default, when it passes --engine and --model. " +
		"With none, it can't choose."
	lines := []string{"", m.fg(theme.TextDefault).Render("Models for side tracks")}
	return append(lines, strings.Split(m.fg(theme.TextMuted).Width(max(1, width)).Render(about), "\n")...)
}

// allowedLines are the list: its head, a row for each model and the
// Add field.
func (m Model) allowedLines(width int) []string {
	t := m.settings.types
	lit := m.settings.editing && t.focus == typeAllowed
	lines := m.allowedHead(width)
	for i, a := range t.tracks.SideModels {
		mark, line := "  ", m.fg(theme.TextDefault).Render(cut(m.allowedName(a), max(0, width-2)))
		if lit && i == m.allowedRow() {
			mark = m.fg(theme.BorderFocus).Render("▸ ")
			line += m.fg(theme.TextMuted).Render("  Enter removes it")
		}
		if en, ok := agents.ByID(a.Engine); ok && a.Model != "" && !m.listed(en, a.Model) {
			line += m.fg(theme.StateWarningText).Render("  " + notListed)
		}
		lines = append(lines, mark+line)
	}
	return append(lines, m.selectField("Add a model", m.themeFieldWidth(), lit && m.allowedRow() == len(t.tracks.SideModels)))
}

// allowedHit is the list's row at bx, by inside the section, -1 for
// none.
func (m Model) allowedHit(bx, by int) int {
	if !m.sideSelected() {
		return -1
	}
	width := m.sectionWidth()
	row := by - len(m.typesHead(width)) - len(m.allowedHead(width))
	n := len(m.settings.types.tracks.SideModels)
	switch {
	case row < 0 || row > n:
		return -1
	case row == n && bx >= m.themeFieldWidth()+2:
		return -1
	}
	return row
}

// pressAllowed acts on the list's selected row: a model is removed,
// Add opens the pickers.
func (m Model) pressAllowed() (Model, tea.Cmd) {
	t := &m.settings.types
	if i := m.allowedRow(); i < len(t.tracks.SideModels) {
		return m.removeSideModel(i)
	}
	items := make([]widget.PickerItem, len(agents.Runners()))
	for i, en := range agents.Runners() {
		items[i] = widget.PickerItem{Label: en.Name}
		if m.engines.settings.Get(en.ID) == nil {
			items[i].Detail = "not added"
		}
	}
	p := widget.NewPicker("Models for side tracks: agent", items, 0)
	m.picker, m.pickerFor = &p, pickSideAgent
	return m, nil
}

// sideAgentPicked acts on what the picker of an allowed model's agent
// did: its models come next.
func (m Model) sideAgentPicked(r widget.PickerResult) (Model, tea.Cmd) {
	switch r {
	case widget.PickerClosed:
		m.picker = nil
	case widget.PickerChosen:
		en := agents.Runners()[m.picker.Cursor]
		m.picker = nil
		return m.modelPicker(en, pickSideModel, "Models for side tracks: "+en.Name+" model")
	}
	return m, nil
}

// addSideModel allows a and saves the list.
func (m Model) addSideModel(a settings.SideModel) (Model, tea.Cmd) {
	t := &m.settings.types
	if slices.Contains(t.tracks.SideModels, a) {
		m.settings.notice = notice{text: m.allowedName(a) + " is allowed already."}
		return m, nil
	}
	t.tracks.SideModels = append(slices.Clone(t.tracks.SideModels), a)
	t.allowedAt = len(t.tracks.SideModels) - 1
	m.settings.notice = notice{text: "The main track may start side tracks on " + m.allowedName(a) + "."}
	return m.saveTypes()
}

// removeSideModel stops allowing the model at row i and saves the list.
func (m Model) removeSideModel(i int) (Model, tea.Cmd) {
	t := &m.settings.types
	gone := t.tracks.SideModels[i]
	t.tracks.SideModels = slices.Delete(slices.Clone(t.tracks.SideModels), i, i+1)
	if len(t.tracks.SideModels) == 0 {
		t.tracks.SideModels = nil
	}
	t.allowedAt = min(t.allowedAt, len(t.tracks.SideModels))
	m.settings.notice = notice{text: "The main track may not start side tracks on " + m.allowedName(gone) + " any more."}
	return m.saveTypes()
}
