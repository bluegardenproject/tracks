package tracksview

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/bluegardenproject/tracks/internal/tmux"
	"github.com/bluegardenproject/tracks/internal/ui/addtrack"
	"github.com/bluegardenproject/tracks/internal/ui/quickaccess"
	"github.com/bluegardenproject/tracks/internal/ui/tracksfilter"
	"github.com/bluegardenproject/tracks/internal/ui/widget"
)

// keyHelp is a key and what it does. The hints and the Keys section
// read the same lists.
type keyHelp struct{ key, help string }

var (
	tabKeys           = []keyHelp{{"Tab", "next tab"}, {"Shift+Tab", "previous tab"}}
	stationKeys       = []keyHelp{{"↑/↓", "select"}, {"Enter", "open"}}
	endedStationKeys  = []keyHelp{{"↑/↓", "select"}, {"Enter", "resume"}}
	archivedKeys      = []keyHelp{{"↑/↓", "select"}, {"Enter", "unarchive"}}
	draftKeys         = []keyHelp{{"↑/↓", "select"}, {"Enter", "start again"}}
	clearFilterKeys   = []keyHelp{{"x", "clear filter"}}
	selectKeys        = []keyHelp{{"↑/↓", "select"}}
	foldKeys          = []keyHelp{{"↑/↓", "select"}, {"Enter", "fold or unfold side tracks"}}
	emptyStationKeys  = []keyHelp{{"Enter", "add a new track"}}
	proxyKeys         = []keyHelp{{"↑/↓", "select"}, {"Enter", "pick the input"}, {"n", "new port"}, {"Delete", "remove"}}
	proxyAddKeys      = []keyHelp{{"Enter", "add the port"}, {"Esc", "cancel"}}
	repoListKeys      = []keyHelp{{"↑/↓", "select"}, {"Enter", "edit"}, {"n", "new"}}
	repoFormKeys      = []keyHelp{{"Tab", "next field"}, {"Shift+Tab", "previous field"}, {"Space", "toggle"}, {"Ctrl+C/V", "copy, paste"}, {"Esc", "back to the list"}}
	settingsListKeys  = []keyHelp{{"↑/↓", "section"}, {"Enter", "open"}}
	generalKeys       = []keyHelp{{"↑/↓", "field"}, {"Enter", "pick a theme or toggle"}, {"Esc", "back"}}
	pickerKeys        = []keyHelp{{"↑/↓", "select"}, {"Enter", "choose"}, {"Esc", "close"}}
	creatorKeys       = []keyHelp{{"Tab", "next"}, {"↑/↓", "token"}, {"Enter", "next or press"}, {"Ctrl+C/V", "copy, paste"}, {"Esc", "back"}}
	scrollKeys        = []keyHelp{{"↑/↓", "scroll"}, {"Esc", "back"}}
	engineListKeys    = []keyHelp{{"↑/↓", "scroll"}, {"Enter", "to the controls"}}
	engineKeys        = []keyHelp{{"Tab", "next"}, {"Shift+Tab", "previous"}, {"Enter", "press"}, {"Esc", "back"}}
	pluginListKeys    = []keyHelp{{"↑/↓", "select"}, {"Enter", "open"}, {"n", "add"}, {"u", "update"}, {"e", "enable/disable"}, {"d", "remove"}, {"r", "refresh"}}
	pluginAddKeys     = []keyHelp{{"Enter", "add"}, {"Ctrl+V", "paste"}, {"Esc", "back"}}
	pluginApproveKeys = []keyHelp{{"←/→", "choose"}, {"↑/↓", "scroll"}, {"Enter", "confirm"}, {"Esc", "decline"}}
	pluginDetailKeys  = []keyHelp{{"Tab", "next"}, {"Space", "toggle"}, {"←/→", "cycle"}, {"Enter", "press"}, {"Esc", "back"}}
	typeKeys          = []keyHelp{{"←/→", "track type"}, {"↑/↓", "field"}, {"Enter", "choose"}, {"Esc", "back"}}
	agentKeys         = []keyHelp{{"↑/↓", "field"}, {"Enter", "choose"}, {"Esc", "back"}}
	githubKeys        = []keyHelp{{"↑/↓", "event"}, {"←/→", "policy"}, {"Enter", "next policy"}, {"Esc", "back"}}
	githubToggleKeys  = []keyHelp{{"↑/↓", "field"}, {"Enter", "toggle"}, {"Esc", "back"}}
	prefixEditKeys    = []keyHelp{{"Enter", "save"}, {"Esc", "cancel"}}
	modelPromptKeys   = []keyHelp{{"Type", "a model id"}, {"Enter", "save"}, {"Esc", "cancel"}}
)

// questionKeys answer q.
func questionKeys(q question) []keyHelp {
	switch {
	case q.kind == askEnd:
		return []keyHelp{{"y/Enter", "end track"}, {"n/Esc", "cancel"}}
	case q.kind == askRecreate:
		return []keyHelp{{"y", "re-create"}, {"n/Esc/Enter", "cancel"}}
	case q.kind == askArchive && len(q.lines) > 0:
		return []keyHelp{{"y", "archive anyway"}, {"n/Esc/Enter", "cancel"}}
	case q.kind == askArchive:
		return []keyHelp{{"y/Enter", "archive"}, {"n/Esc", "cancel"}}
	case len(q.lines) > 0:
		return []keyHelp{{"y", "derail anyway"}, {"n/Esc/Enter", "cancel"}}
	}
	return []keyHelp{{"y", "derail"}, {"n/Esc/Enter", "cancel"}}
}

// prefixKeys are the keys every window of the session has, behind the
// tmux prefix.
func prefixKeys() []keyHelp {
	keys := make([]keyHelp, len(tmux.Bindings))
	for i, b := range tmux.Bindings {
		keys[i] = keyHelp{"Ctrl+b " + b.Shown(), b.Help}
	}
	return keys
}

// keyGroup is a titled list in the Keys section.
type keyGroup struct {
	title string
	keys  []keyHelp
}

func keyGroups() []keyGroup {
	station := append([]keyHelp{}, stationKeys...)
	station = append(station, keyHelp{"Enter", "resume an ended track"})
	for _, a := range slices.Concat(openActions, endedActions[:3], archivedActions[:1]) {
		station = append(station, keyHelp{a.key, strings.ToLower(a.label[:1]) + a.label[1:]})
	}
	station = append(station, keyHelp{"x", "clear the filter"}, keyHelp{"f", "paste a link into Fast Review"})
	return []keyGroup{
		{"Tracks window", tabKeys},
		{"Station", station},
		{"Proxy", append(append([]keyHelp{}, proxyKeys...), proxyAddKeys...)},
		{"Repositories", append(append([]keyHelp{}, repoListKeys...), repoFormKeys...)},
		{"Engines", append(append([]keyHelp{}, engineListKeys...), engineKeys...)},
		{"Plugins", append(append([]keyHelp{}, pluginListKeys...), pluginDetailKeys...)},
		{"Model field", modelPromptKeys},
		{"Settings", append(append([]keyHelp{}, settingsListKeys...), generalKeys...)},
		{"Theme picker", pickerKeys},
		{"Theme Creator", creatorKeys},
		{"Every window", append(prefixKeys(), keyHelp{"Click", "a track in the footer to switch to it"})},
		{"Quick Access", fromWidget(quickaccess.Keys)},
		{"New track", fromWidget(addtrack.Keys)},
		{"Tracks filter", fromWidget(tracksfilter.Keys)},
		{"Rename track", renameKeys},
	}
}

func fromWidget(keys []widget.KeyHelp) []keyHelp {
	out := make([]keyHelp, len(keys))
	for i, k := range keys {
		out[i] = keyHelp{k.Key, k.Help}
	}
	return out
}

func joinKeys(key, text lipgloss.Style, keys []keyHelp) string {
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = key.Render(k.key) + text.Render(" "+k.help)
	}
	return strings.Join(parts, text.Render(" · "))
}
