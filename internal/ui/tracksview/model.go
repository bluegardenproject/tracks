// Package tracksview is the Tracks window, window 0 of every Tracks
// session: the banner, and the tabs Station, Proxy, Repositories,
// Engines, Plugins and Settings, switched with Tab, Shift+Tab or a
// click. Station lists the tracks, Proxy the output ports and what they
// forward to, Repositories manages the repos, Engines sets up the agent
// CLIs, Plugins manages installed plugins, Settings holds the
// preferences and the theme creator.
package tracksview

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/internal/theme"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/ui/confirm"
	"github.com/bluegardenproject/tracks/internal/ui/source"
	"github.com/bluegardenproject/tracks/internal/ui/style"
	"github.com/bluegardenproject/tracks/internal/ui/themecreator"
	"github.com/bluegardenproject/tracks/internal/ui/widget"
)

// TrackFunc acts on the track with number.
type TrackFunc func(number int) error

// Config is what the Tracks window is built from. Everything but
// Version and Theme may be nil.
type Config struct {
	Version string
	Theme   theme.Theme // the applied theme
	Tracks  source.Source
	// Watch calls changed once connected to the daemon and after each
	// change to the tracks, until the connection breaks; nil reads the
	// tracks once.
	Watch func(ctx context.Context, changed func()) error
	// Open switches to a track, End closes it.
	Open, End TrackFunc
	// Resume starts an ended track again.
	Resume ResumeFunc
	// Archive takes an ended track out of Station, removing its
	// worktrees and branches first; Derail deletes it for good. Lost is
	// their check: the work they would lose, one line per repo.
	Archive DiscardFunc
	Derail  DiscardFunc
	Lost    func(id string) ([]string, error)
	// Promote makes an Ask or Plan track a Work track and switches to
	// it, telling progress each slow step.
	Promote func(id string, progress func(string)) error
	// Restart starts an open track's agent again once it exited, telling
	// progress each slow step.
	Restart func(id string, progress func(string)) error
	// DismissFailures clears a track's server and setup errors.
	DismissFailures func(id string) error
	// SetTitle renames a track: the name it's shown under, "" for its
	// slug.
	SetTitle func(id, title string) error
	// Unarchive puts an archived track back in Station; SetFilter puts
	// Station under a filter, the zero Filter clearing it.
	Unarchive func(id string) error
	SetFilter func(track.Filter) error
	// SetUnfolded shows a main track's side tracks unfolded, or folds
	// them again.
	SetUnfolded func(id string, unfolded bool) error
	// FastReview opens a Review track on a pull request link.
	FastReview FastReviewFunc
	// FastWork opens the Fast Work form over the window.
	FastWork func() error
	// NewTrack opens the New track form and returns once it closes;
	// StartDraft opens it filled with a draft, DiscardDraft deletes one.
	NewTrack     func() error
	StartDraft   func(id string) error
	DiscardDraft func(id string) error
	// Proxy reads and changes the proxy's output ports.
	Proxy source.Proxy
	// Repos manages the repositories; ReposErr is why there are none,
	// such as a database that didn't open.
	Repos    source.Repos
	ReposErr error
	// Plugins manages installed plugins; PluginsErr is why there are
	// none, such as a database that didn't open.
	Plugins    source.Plugins
	PluginsErr error
	// Themes lists, chooses and saves themes; ThemesDir is where users
	// put theme files.
	Themes    source.Themes
	ThemesDir string
	// Engines keeps the engines' settings and asks their CLIs;
	// TrackTypes each track type's default agent and model.
	Engines    source.Engines
	TrackTypes source.TrackTypes
	// Agents the agents beside a track's own, such as the reviewer.
	Agents source.Agents
	// History keeps Tracks History, the auto-archive settings.
	History source.History
	// Notifications keeps Settings → General → Notifications.
	Notifications source.Notifications
	// GitHub keeps Settings → GitHub, the side tracks' policies.
	GitHub source.GitHub
	// About is what the Settings tab's About section lists, label and
	// value.
	About [][2]string
}

// Model is the Tracks window.
type Model struct {
	version         string
	theme           theme.Theme
	palette         style.Palette
	source          source.Source
	watchFn         func(ctx context.Context, changed func()) error
	changes         chan watchMsg // from watchFn, nil without it
	open, end       TrackFunc
	resume          ResumeFunc
	promote         func(id string, progress func(string)) error
	restart         func(id string, progress func(string)) error
	archiveFn       DiscardFunc
	derailFn        DiscardFunc
	lostFn          func(id string) ([]string, error)
	unarchive       func(id string) error
	dismissFailures func(id string) error
	setTitle        func(id, title string) error
	setFilter       func(track.Filter) error
	setUnfolded     func(id string, unfolded bool) error
	newTrack        func() error
	fastReview      FastReviewFunc
	fastWork        func() error
	startDraft      func(id string) error
	discardDraft    func(id string) error
	proxySource     source.Proxy
	proxy           proxyTab
	repoSource      source.Repos
	reposErr        error
	pluginSource    source.Plugins
	pluginsErr      error
	themeSource     source.Themes
	themesDir       string
	engineSource    source.Engines
	typeSource      source.TrackTypes
	agentSource     source.Agents
	historySource   source.History
	notifySource    source.Notifications
	githubSource    source.GitHub
	aboutFacts      [][2]string
	width, height   int
	tab             int
	station         station
	repos           repoTab
	settings        settingsTab
	engines         enginesTab
	plugins         pluginsTab
	// picker, when set, is open over the window.
	picker *widget.Picker
	// pickerFor is what it chooses, and pickerEngine the engine for
	// pickTypeEffort.
	pickerFor    int
	pickerEngine string
	// prompt, when set, is open over the window for a model id: the
	// engine's default (pickModel), a track type's (pickTypeModel), the
	// reviewer's (pickReviewerModel) or an allowed side model's
	// (pickSideModel), of the engine promptEngine.
	prompt       *widget.TextPrompt
	promptFor    int
	promptEngine string
	// noticeSeq counts each tab's notices, so only the latest one's
	// clock ends it.
	noticeSeq [tabSettings + 1]int
}

// New returns the Tracks window for c.
func New(c Config) Model {
	m := Model{version: c.Version, theme: c.Theme, palette: style.New(c.Theme), source: c.Tracks,
		station: station{hover: -1, hoverButton: -1, fast: newFastInput()}, fastReview: c.FastReview, fastWork: c.FastWork, open: c.Open, end: c.End, newTrack: c.NewTrack, startDraft: c.StartDraft, discardDraft: c.DiscardDraft,
		resume: c.Resume, promote: c.Promote, restart: c.Restart, archiveFn: c.Archive, derailFn: c.Derail, lostFn: c.Lost, unarchive: c.Unarchive, dismissFailures: c.DismissFailures, setTitle: c.SetTitle, setFilter: c.SetFilter, setUnfolded: c.SetUnfolded,
		proxySource: c.Proxy, proxy: newProxyTab(),
		repoSource: c.Repos, reposErr: c.ReposErr, repos: repoTab{selected: -1, hover: -1, hoverField: -1},
		pluginSource: c.Plugins, pluginsErr: c.PluginsErr, plugins: newPluginsTab(),
		themeSource: c.Themes, themesDir: c.ThemesDir, aboutFacts: c.About, settings: newSettingsTab(c.Theme),
		engineSource: c.Engines, typeSource: c.TrackTypes, agentSource: c.Agents, historySource: c.History, notifySource: c.Notifications, githubSource: c.GitHub, engines: newEnginesTab()}
	if c.Watch != nil {
		m.watchFn, m.changes = c.Watch, make(chan watchMsg, 1)
	}
	return m.showRepo(-1).showPlugin(-1)
}

// Init reads the tracks, repos and themes, and follows the tracks'
// changes.
func (m Model) Init() tea.Cmd {
	_, proxy := m.loadProxy(false)
	return tea.Batch(m.loadTracks(), m.watch(), m.nextChange(), m.loadRepos(), m.loadPlugins(), m.loadThemes(), m.loadTypes(), m.loadAgents(), m.loadHistory(), m.loadNotify(), m.loadGitHub(),
		proxy, m.nextProxyTick())
}

// Update handles resizes, data and input. The Tracks window never quits
// on its own.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if msg, ok := msg.(noticeExpiredMsg); ok {
		return m.expire(msg), nil
	}
	before := m.notices()
	next, cmd := m.update(msg)
	next, clock := next.(Model).timeNotices(before)
	return next, tea.Batch(cmd, clock)
}

func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.repos.form.setWidth(m.inputWidth())
		m.plugins.form.setWidth(m.pluginInputWidth())
		if m.plugins.confirm != nil {
			w, h := m.confirmSize(m.plugins.confirm.q)
			updated, _ := m.plugins.confirm.model.Update(tea.WindowSizeMsg{Width: w, Height: h})
			m.plugins.confirm.model = updated.(confirm.Model)
		}
		m.settings.creator.SetSize(m.sectionWidth(), m.sectionHeight())
		if m.station.rename != nil {
			m.station.rename.scroll(m.renameTextWidth())
		}
		return m.scrollStation().scrollRepos().scrollForm().scrollPlugins(), nil
	case tracksMsg:
		return m.setTracks(msg), nil
	case watchMsg:
		return m.watched(msg)
	case doneMsg:
		return m.done(msg)
	case resumeEvent:
		return m.resumed(msg)
	case progressEvent:
		return m.progressed(msg)
	case checkedMsg:
		return m.checked(msg), nil
	case archivedMsg:
		return m.archived(msg)
	case derailedMsg:
		return m.derailed(msg)
	case reposMsg:
		return m.setRepos(msg), nil
	case proxyMsg:
		return m.setProxy(msg), nil
	case proxyTickMsg:
		return m.proxyTicked()
	case proxyChangedMsg:
		return m.proxyChanged(msg)
	case suggestMsg:
		return m.suggested(msg), nil
	case repoSavedMsg:
		next, cmd := m.saved(msg)
		return next.scrollForm(), cmd
	case repoDeletedMsg:
		return m.deleted(msg)
	case pluginsMsg:
		return m.setPlugins(msg)
	case pluginAddPendingMsg:
		return m.pluginAddPending(msg)
	case pluginAddedMsg:
		return m.pluginAdded(msg)
	case pluginUpdatePendingMsg:
		return m.pluginUpdatePending(msg)
	case pluginUpdatedMsg:
		return m.pluginUpdated(msg)
	case pluginToggledMsg:
		return m.pluginToggled(msg)
	case pluginRemovedMsg:
		return m.pluginRemoved(msg)
	case pluginSettingsSavedMsg:
		return m.pluginSettingsSaved(msg)
	case pluginMCPMsg:
		return m.setPluginMCP(msg), nil
	case themesMsg:
		return m.setThemes(msg), nil
	case chosenMsg:
		return m.chosen(msg), nil
	case enginesMsg:
		return m.setEngines(msg), nil
	case engineCheckedMsg:
		return m.engineChecked(msg)
	case engineMCPMsg:
		return m.engineMCP(msg), nil
	case enginesSavedMsg:
		return m.enginesSaved(msg)
	case typesMsg:
		return m.setTypes(msg), nil
	case historyMsg:
		return m.setHistory(msg), nil
	case historySavedMsg:
		return m.historySaved(msg)
	case notifyMsg:
		return m.setNotify(msg), nil
	case notifySavedMsg:
		return m.notifySaved(msg)
	case githubMsg:
		return m.setGitHub(msg), nil
	case githubSavedMsg:
		return m.githubSaved(msg)
	case agentsMsg:
		return m.setAgents(msg), nil
	case agentsSavedMsg:
		return m.agentsSaved(msg)
	case typesSavedMsg:
		return m.typesSaved(msg)
	case themecreator.SaveMsg, themecreator.CreateMsg, themecreator.SavedMsg, themecreator.DoneMsg, themecreator.StayMsg, themecreator.LoadMsg:
		return m.creatorMsg(msg)
	}
	if m.plugins.confirm != nil {
		switch msg.(type) {
		case tea.KeyPressMsg, tea.MouseClickMsg, tea.MouseMotionMsg:
			return m.confirmMsg(msg)
		case tea.PasteMsg, tea.ClipboardMsg, tea.MouseWheelMsg:
			return m, nil
		}
	}
	if m.station.rename != nil {
		return m.renameMsg(msg)
	}
	if m.prompt != nil {
		switch msg := msg.(type) {
		case tea.KeyPressMsg:
			return m.promptKey(msg)
		case tea.PasteMsg:
			return m.promptPaste(msg), nil
		case tea.ClipboardMsg:
			return m.promptPaste(tea.PasteMsg{Content: msg.Content}), nil
		case tea.MouseClickMsg:
			return m.promptMouse(msg)
		case tea.MouseMotionMsg, tea.MouseWheelMsg:
			return m, nil
		}
	}
	if m.picker != nil {
		switch msg := msg.(type) {
		case tea.MouseClickMsg, tea.MouseMotionMsg, tea.MouseWheelMsg:
			return m.pickerMouse(msg)
		case tea.KeyPressMsg:
			return m.pickerKey(msg.String())
		case tea.PasteMsg, tea.ClipboardMsg:
			return m, nil
		}
	}
	switch msg := msg.(type) {
	case tea.MouseClickMsg:
		return m.click(msg.Mouse())
	case tea.MouseMotionMsg:
		return m.hover(msg.Mouse()), nil
	case tea.MouseWheelMsg:
		key := "down"
		if msg.Mouse().Button == tea.MouseWheelUp {
			key = "up"
		}
		switch {
		case m.tab == tabStation:
			next, cmd, _ := m.stationKey(key)
			return next, cmd
		case m.tab == tabProxy:
			step := 3
			if key == "up" {
				step = -3
			}
			return m.scrollProxyBy(step), nil
		case m.tab == tabRepositories && (m.repos.editing || m.onRepoForm(msg.Mouse().X)):
			step := 3
			if key == "up" {
				step = -3
			}
			return m.scrollFormBy(step), nil
		case m.tab == tabRepositories:
			next, cmd, _ := m.repoListKey(key)
			return next, cmd
		case m.tab == tabEngines:
			step := 3
			if key == "up" {
				step = -3
			}
			return m.scrollEnginesBy(step), nil
		case m.tab == tabPlugins && (m.plugins.editing || m.plugins.pendingAdd != nil || m.plugins.pendingUpdate != nil || m.onPluginDetail(msg.Mouse().X)):
			step := 3
			if key == "up" {
				step = -3
			}
			return m.scrollPluginDetailBy(step), nil
		case m.tab == tabPlugins:
			next, cmd, _ := m.pluginListKey(key)
			return next, cmd
		case m.tab == tabSettings:
			return m.settingsWheel(msg)
		}
	case tea.PasteMsg:
		switch {
		case m.tab == tabStation:
			return m.fastPaste(msg)
		case m.tab == tabProxy:
			return m.proxyPaste(msg)
		case m.tab == tabRepositories:
			return m.repoPaste(msg)
		case m.tab == tabPlugins:
			return m.pluginPaste(msg)
		case m.creatorFocused():
			return m.creatorMsg(msg)
		case m.editingPrefix():
			return m.agentsPaste(msg)
		}
	case tea.ClipboardMsg:
		paste := tea.PasteMsg{Content: msg.Content}
		switch {
		case m.tab == tabStation && m.station.fast.Focused():
			return m.fastPaste(msg)
		case m.tab == tabProxy && m.proxy.adding:
			return m.proxyPaste(paste)
		case m.tab == tabRepositories && m.repos.editing:
			return m.repoPaste(paste)
		case m.tab == tabPlugins && m.plugins.editing:
			return m.pluginPaste(paste)
		case m.creatorFocused():
			return m.creatorMsg(paste)
		case m.editingPrefix():
			return m.agentsPaste(paste)
		}
	case tea.KeyPressMsg:
		return m.key(msg)
	default:
		switch {
		case m.tab == tabStation && m.station.fast.Focused():
			return m.fastPaste(msg)
		case m.creatorFocused():
			return m.creatorMsg(msg)
		case m.tab == tabProxy && m.proxy.adding:
			return m.proxyPaste(msg)
		case m.tab == tabRepositories && m.repos.editing:
			return m.repoPaste(msg)
		case m.tab == tabPlugins && m.plugins.editing:
			return m.pluginPaste(msg)
		case m.editingPrefix():
			return m.agentsPaste(msg)
		}
	}
	return m, nil
}

// View renders the window full screen.
func (m Model) View() tea.View {
	v := tea.NewView(m.withConfirm(m.withRename(m.withPrompt(m.withPicker(m.render())))))
	v.MouseMode = tea.MouseModeAllMotion
	v.AltScreen = true
	v.WindowTitle = "Tracks"
	return v
}
