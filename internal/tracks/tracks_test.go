package tracks

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/settings"
	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/trackwin"
	"github.com/bluegardenproject/tracks/internal/workspace"
)

var errStep = errors.New("step failed")

type failingStore struct {
	*store.Store
	fail bool
}

func (s *failingStore) AddTrack(ctx context.Context, t track.Track) error {
	if s.fail {
		return errStep
	}
	return s.Store.AddTrack(ctx, t)
}

func (s *failingStore) AddTrackRepo(ctx context.Context, id string, r track.Repo) error {
	if s.fail {
		return errStep
	}
	return s.Store.AddTrackRepo(ctx, id, r)
}

func (s *failingStore) Promote(ctx context.Context, t track.Track) error {
	if s.fail {
		return errStep
	}
	return s.Store.Promote(ctx, t)
}

func (s *failingStore) Rename(ctx context.Context, id, name string) error {
	if s.fail {
		return errStep
	}
	return s.Store.Rename(ctx, id, name)
}

type fakeWorktrees struct {
	fail, failRestore bool
	removed           []string // Remove's tracks
	cleaned           []string // RemoveWorktrees' tracks, when it had some
	discarded         []string // Discard's tracks
	lost              []workspace.Unsaved
	renamed           map[string]string // repo name to branch
	gone              map[string]bool   // repos whose worktree is gone
	// root, when set, is where worktrees go, made as real folders;
	// else they're under /wt and don't exist.
	root string
	// pushed are the branches origin has, for Pushed.
	pushed map[string]bool
}

func (w *fakeWorktrees) Pushed(_ context.Context, _, branch string) (bool, error) {
	return w.pushed[branch], nil
}

func (w *fakeWorktrees) path(id, name string) string {
	if w.root == "" {
		return "/wt/" + id + "/" + name
	}
	p := filepath.Join(w.root, id, name)
	_ = os.MkdirAll(p, 0o700)
	return p
}

func (w *fakeWorktrees) Add(_ context.Context, t track.Track, progress func(string)) ([]track.Repo, error) {
	if w.fail {
		return nil, errStep
	}
	progress("Fetching…")
	repos := slices.Clone(t.Repos)
	if t.Kind.Worktrees() {
		for i := range repos {
			repos[i].Worktree = w.path(t.ID, repos[i].Name)
			if repos[i].Branch == "" {
				repos[i].Branch = track.Branch(t.ID)
			}
		}
	}
	return repos, nil
}

func (w *fakeWorktrees) AddRepo(_ context.Context, id string, r track.Repo, branch string, progress func(string)) (track.Repo, error) {
	if w.fail {
		return track.Repo{}, errStep
	}
	progress("Fetching…")
	r.Worktree, r.Branch = w.path(id, r.Name), branch
	return r, nil
}

func (w *fakeWorktrees) Remove(_ context.Context, t track.Track) error {
	w.removed = append(w.removed, t.ID)
	return nil
}

func (w *fakeWorktrees) Missing(t track.Track) []track.Repo {
	var out []track.Repo
	for _, r := range t.Repos {
		if w.gone[r.Name] {
			out = append(out, r)
		}
	}
	return out
}

func (w *fakeWorktrees) Restore(_ context.Context, t track.Track, progress func(string)) ([]track.Repo, error) {
	if w.failRestore {
		return nil, errStep
	}
	made := w.Missing(t)
	for _, r := range made {
		progress("Re-creating the worktree for " + r.Name + "…")
	}
	return made, nil
}

// Branches puts the repos named in renamed on their new branch.
func (w *fakeWorktrees) Branches(_ context.Context, t track.Track) []track.Repo {
	repos := slices.Clone(t.Repos)
	for i, r := range repos {
		if b, ok := w.renamed[r.Name]; ok {
			repos[i].Branch = b
		}
	}
	return repos
}

func (w *fakeWorktrees) Lost(context.Context, track.Track) ([]workspace.Unsaved, error) {
	return w.lost, nil
}

func (w *fakeWorktrees) Discard(_ context.Context, t track.Track) error {
	w.discarded = append(w.discarded, t.ID)
	return nil
}

func (w *fakeWorktrees) RemoveWorktrees(_ context.Context, id string, repos []track.Repo) error {
	if len(repos) > 0 {
		w.cleaned = append(w.cleaned, id)
	}
	return nil
}

type fakeWindows struct {
	windows []trackwin.Info
	opened  []trackwin.Spec
	// respawned are the specs windows were respawned on.
	respawned []trackwin.Spec
	closed    []string
	// endedHidden are the tracks whose hidden panes were closed.
	endedHidden []string
	fail        bool
	// attention is each window's mark, as last set; screens what each
	// window's agent pane shows.
	attention map[string]bool
	screens   map[string]string
	// lastKeys are when a client showing each window last had a key;
	// pasted what Paste pasted, after its window.
	lastKeys map[string]time.Time
	pasted   []string
	// whilePasting runs inside Paste, which then fails with pasteErr;
	// whileChecking inside LastKey.
	whilePasting  func()
	whileChecking func()
	// scrolled says whose agent pane is in copy mode; platforms are the
	// open Platforms' commands, by window.
	scrolled  map[string]bool
	scrollErr error
	platforms map[string]string
	pasteErr  error
	// buttons is each window's buttons; prompts the lines typed into the
	// agents, as "<window> <text>".
	buttons map[string]string
	prompts []string
	// info is each window's footer info; infoWrites counts the writes.
	info       map[string]string
	infoWrites int
}

func (w *fakeWindows) Buttons(window, buttons string) error {
	if w.buttons == nil {
		w.buttons = map[string]string{}
	}
	w.buttons[window] = buttons
	return nil
}

func (w *fakeWindows) Info(window, text string) error {
	if w.info == nil {
		w.info = map[string]string{}
	}
	w.info[window] = text
	w.infoWrites++
	return nil
}

func (w *fakeWindows) Prompt(window, text string) error {
	w.prompts = append(w.prompts, window+" "+text)
	return nil
}

func (w *fakeWindows) Screen(window string) (string, error) { return w.screens[window], nil }

func (w *fakeWindows) StyledScreen(window string) (string, error) { return w.screens[window], nil }

func (w *fakeWindows) LastKey(window string) (time.Time, error) {
	if w.whileChecking != nil {
		w.whileChecking()
	}
	return w.lastKeys[window], nil
}

func (w *fakeWindows) Scrolled(window string) (bool, error) { return w.scrolled[window], w.scrollErr }

func (w *fakeWindows) LeaveScroll(window string) error {
	delete(w.scrolled, window)
	return nil
}

func (w *fakeWindows) Platforms() (map[string]string, error) {
	out := map[string]string{}
	for window := range w.platforms {
		out[window] = "%p" + window
	}
	return out, nil
}

func (w *fakeWindows) FitPlatforms() error { return nil }

func (w *fakeWindows) OpenPlatform(window, command string) error {
	if w.platforms == nil {
		w.platforms = map[string]string{}
	}
	w.platforms[window] = command
	return nil
}

func (w *fakeWindows) Paste(window, text string) error {
	w.pasted = append(w.pasted, window+" "+text)
	if w.whilePasting != nil {
		w.whilePasting()
	}
	return w.pasteErr
}

func (w *fakeWindows) List() ([]trackwin.Info, error) { return w.windows, nil }

func (w *fakeWindows) Attention(window string, on bool) error {
	if w.attention == nil {
		w.attention = map[string]bool{}
	}
	w.attention[window] = on
	return nil
}

func (w *fakeWindows) Open(s trackwin.Spec) (trackwin.Window, error) {
	w.opened = append(w.opened, s)
	id := "@" + s.Name
	if w.fail {
		// The window exists but setting it up failed.
		return trackwin.Window{ID: id}, errStep
	}
	w.windows = append(w.windows, trackwin.Info{Number: len(w.windows) + 1, Window: id, Track: s.Track, Name: s.Name})
	return trackwin.Window{ID: id, Agent: "%1"}, nil
}

func (w *fakeWindows) Respawn(window string, s trackwin.Spec) (trackwin.Window, error) {
	w.respawned = append(w.respawned, s)
	if w.fail {
		return trackwin.Window{ID: window}, errStep
	}
	for i := range w.windows {
		if w.windows[i].Window == window {
			w.windows[i].Exit = ""
		}
	}
	return trackwin.Window{ID: window, Agent: "%1"}, nil
}

func (w *fakeWindows) EndHidden(track string) error {
	w.endedHidden = append(w.endedHidden, track)
	return nil
}

func (w *fakeWindows) Close(window string) error {
	w.closed = append(w.closed, window)
	w.windows = slices.DeleteFunc(w.windows, func(in trackwin.Info) bool { return in.Window == window })
	return nil
}

type fakeEngine struct {
	failSession, failCommand bool
	spec                     agents.Spec
	replies                  map[string]string // by session
	unstarted                bool              // sessions have no transcript
}

func (e *fakeEngine) Started(string) bool { return !e.unstarted }

func (e *fakeEngine) LastReply(session string) string { return e.replies[session] }

func (e *fakeEngine) Session(context.Context, string) (string, error) {
	if e.failSession {
		return "", errStep
	}
	return "session-1", nil
}

func (e *fakeEngine) Command(s agents.Spec) (agents.Start, error) {
	e.spec = s
	if e.failCommand {
		return agents.Start{}, errStep
	}
	return agents.Start{Command: "claude 'go'", Dir: "/start"}, nil
}

type fixture struct {
	svc       *Service
	store     *failingStore
	worktrees *fakeWorktrees
	windows   *fakeWindows
	engine    *fakeEngine
	engines   settings.Engines
	types     settings.Tracks
	history   settings.History
}

func newFixture(t *testing.T) *fixture {
	ctx := context.Background()
	dir := t.TempDir()
	st, err := store.Open(ctx, filepath.Join(dir, "tracks.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	f := &fixture{
		store: &failingStore{Store: st}, worktrees: &fakeWorktrees{}, windows: &fakeWindows{}, engine: &fakeEngine{},
		engines: settings.Engines{Claude: &settings.Engine{Model: "opus"}},
	}
	for _, r := range []store.Repo{{Name: "api", BaseBranch: "main", DraftPRs: true}, {Name: "web", BaseBranch: "develop"}} {
		r.Path = filepath.Join(dir, r.Name)
		if err := os.Mkdir(r.Path, 0o700); err != nil {
			t.Fatal(err)
		}
		if _, err := st.AddRepo(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	n := 0
	f.svc = &Service{
		Store: f.store, Worktrees: f.worktrees, Windows: f.windows,
		Settings: func() (settings.Settings, error) {
			return settings.Settings{Engines: f.engines, Tracks: f.types, History: f.history}, nil
		},
		Engines: map[string]Engine{"claude": f.engine, "cursor": f.engine},
		Now:     func() time.Time { return time.UnixMilli(1_790_000_000_000) },
		NewID: func() string {
			n++
			return "20260928-101500-abc12" + string(rune('0'+n))
		},
		SocketDir: "/data", BinDir: "/data/bin", HooksDir: filepath.Join(dir, "hooks"),
	}
	return f
}

func (f *fixture) saved(t *testing.T) []track.Track {
	open, err := f.store.OpenTracks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return open
}

func TestCreateWork(t *testing.T) {
	f := newFixture(t)
	var steps []string
	got, err := f.svc.Create(context.Background(), Request{
		Kind: track.Work, Repos: []string{"api", "web"}, Prompt: "Fix the login redirect", Terminal: true,
	}, func(s string) { steps = append(steps, s) })
	if err != nil {
		t.Fatal(err)
	}

	tr := got.Track
	if tr.Name != "fix-the-login-redirect" || tr.Engine != "claude" || tr.Model != "opus" || tr.Session != "session-1" {
		t.Errorf("track = %+v", tr)
	}
	if len(tr.Repos) != 2 || tr.Repos[0].Worktree == "" || tr.Repos[1].Base != "develop" {
		t.Errorf("repos = %+v", tr.Repos)
	}
	spec := f.windows.opened[0]
	if spec.Track != tr.ID || spec.Kind != "work" || spec.Repo != "api,web" || spec.Dir != "/start" ||
		spec.Agent != (trackwin.Process{Title: "Claude Code", Command: "claude 'go'"}) || spec.Terminals != 1 {
		t.Errorf("window = %+v", spec)
	}
	if cmd := f.windows.platforms[got.Window.ID]; !strings.Contains(cmd, "TRACKS_ID='"+tr.ID+"'") {
		t.Errorf("the new window's Platform runs %q, want one for the track", cmd)
	}
	if e := f.engine.spec; !e.Auto || !slices.Equal(e.DraftPRs, []string{"api"}) || e.Program != "claude" || e.BinDir != "/data/bin" {
		t.Errorf("engine spec = %+v", e)
	}
	if !slices.Equal(steps, []string{"Fetching…", "Starting Claude Code…"}) {
		t.Errorf("progress = %q", steps)
	}
	if saved := f.saved(t); len(saved) != 1 || saved[0].ID != tr.ID || saved[0].Repos[0].Worktree != tr.Repos[0].Worktree {
		t.Errorf("saved = %+v", saved)
	}
	if tr.Title != "" {
		t.Errorf("a track without a name has the title %q", tr.Title)
	}
}

func TestCreateKeepsTheName(t *testing.T) {
	f := newFixture(t)
	got, err := f.svc.Create(context.Background(), Request{Kind: track.Ask, Name: "  Why is login slow? ", Prompt: "Why"}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	if got.Track.Title != "Why is login slow?" || got.Track.Name != "why-is-login-slow" {
		t.Errorf("title %q, slug %q", got.Track.Title, got.Track.Name)
	}
	if saved := f.saved(t); saved[0].Title != "Why is login slow?" {
		t.Errorf("saved title %q", saved[0].Title)
	}
}

func TestCreateRollsBack(t *testing.T) {
	for _, c := range []struct {
		step           string
		fail           func(*fixture)
		removed, close bool
	}{
		{"session", func(f *fixture) { f.engine.failSession = true }, false, false},
		{"worktrees", func(f *fixture) { f.worktrees.fail = true }, false, false},
		{"command", func(f *fixture) { f.engine.failCommand = true }, true, false},
		{"window", func(f *fixture) { f.windows.fail = true }, true, true},
		{"save", func(f *fixture) { f.store.fail = true }, true, true},
	} {
		t.Run(c.step, func(t *testing.T) {
			f := newFixture(t)
			c.fail(f)
			_, err := f.svc.Create(context.Background(), Request{Kind: track.Work, Repos: []string{"api"}, Prompt: "Fix it"}, func(string) {})
			if !errors.Is(err, errStep) {
				t.Fatalf("err = %v", err)
			}
			if got := len(f.worktrees.removed) == 1; got != c.removed {
				t.Errorf("worktrees removed: %v, want %v", got, c.removed)
			}
			if got := len(f.windows.closed) == 1; got != c.close {
				t.Errorf("window closed: %v, want %v", got, c.close)
			}
			if saved := f.saved(t); len(saved) != 0 {
				t.Errorf("saved %d tracks", len(saved))
			}
			if len(f.svc.claimed) != 0 {
				t.Errorf("window names still claimed: %v", f.svc.claimed)
			}
		})
	}
}

func TestCreateChecks(t *testing.T) {
	doc := filepath.Join(t.TempDir(), "deck.pptx")
	if err := os.WriteFile(doc, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name    string
		req     Request
		engines *settings.Engines
		want    string
	}{
		{"no engine", Request{Kind: track.Work, Repos: []string{"api"}, Prompt: "x"}, &settings.Engines{}, "Add an engine"},
		{"unknown repo", Request{Kind: track.Work, Repos: []string{"shop"}, Prompt: "x"}, nil, "no repo shop"},
		{"work alone", Request{Kind: track.Work, Prompt: "x"}, nil, "at least one repo"},
		{"no prompt", Request{Kind: track.Ask, Prompt: " \n"}, nil, "Enter a prompt"},
		{"review two repos", Request{Kind: track.Review, Repos: []string{"api", "web"}, ReviewRef: "feat/x", Prompt: "x"}, nil, "one repo"},
		{"review a GitLab link", Request{Kind: track.Review, Repos: []string{"api"}, ReviewRef: "https://gitlab.com/a/b/-/merge_requests/1", Prompt: "x"}, nil, "isn't a GitHub"},
		{"doc missing", Request{Kind: track.Doc, Document: "/no/such/file.md", Prompt: "x"}, nil, "no file or folder"},
		{"doc office file", Request{Kind: track.Doc, Document: doc, Prompt: "x"}, nil, "PowerPoint"},
		{"candor", Request{Kind: track.Doc, Document: filepath.Dir(doc), Candor: 11, Prompt: "x"}, nil, "Candor goes"},
		{"kind", Request{Kind: "fix", Prompt: "x"}, nil, "no track type"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			if c.engines != nil {
				f.engines = *c.engines
			}
			_, err := f.svc.Create(context.Background(), c.req, func(string) {})
			var p Problem
			if !errors.As(err, &p) || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want a problem with %q", err, c.want)
			}
			if len(f.windows.opened) != 0 || len(f.saved(t)) != 0 {
				t.Error("a rejected request made something")
			}
		})
	}
}

func TestCreateRunsOnTheTypesAgent(t *testing.T) {
	ctx := context.Background()
	doc := filepath.Join(t.TempDir(), "spec.md")
	if err := os.WriteFile(doc, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f := newFixture(t)
	f.engines = settings.Engines{Claude: &settings.Engine{Model: "opus"}, Cursor: &settings.Engine{Model: "gpt-5"}}
	f.types.Set("ask", &settings.TrackType{Engine: "cursor", Effort: "high"})
	f.types.Set("plan", &settings.TrackType{Engine: "claude", Model: "sonnet", Effort: "high"})
	for _, c := range []struct {
		kind                  track.Kind
		engine, model, effort string
	}{
		{track.Ask, "cursor", "gpt-5", ""},
		{track.Plan, "claude", "sonnet", "high"},
		{track.Doc, "claude", "opus", ""},
	} {
		req := Request{Kind: c.kind, Prompt: "Why"}
		if c.kind == track.Doc {
			req.Document = doc
		}
		got, err := f.svc.Create(ctx, req, func(string) {})
		if err != nil {
			t.Fatalf("%s: %v", c.kind, err)
		}
		if got.Track.Engine != c.engine || got.Track.Model != c.model || got.Track.Effort != c.effort {
			t.Errorf("%s runs on %s, %q, %q; want %s, %q, %q", c.kind, got.Track.Engine, got.Track.Model, got.Track.Effort, c.engine, c.model, c.effort)
		}
	}

	f.engines.Cursor = nil
	opened := len(f.windows.opened)
	_, err := f.svc.Create(ctx, Request{Kind: track.Ask, Prompt: "Why"}, func(string) {})
	var p Problem
	if !errors.As(err, &p) || err.Error() != "Add Cursor on the Engines tab, or pick another agent for Ask tracks in Settings → Tracks." {
		t.Errorf("an agent that isn't added: %v", err)
	}
	if len(f.windows.opened) != opened {
		t.Error("a refused create opened a window")
	}
}

func TestCreateRunsOnTheAgentPicked(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.engines = settings.Engines{Claude: &settings.Engine{Model: "opus"}, Cursor: &settings.Engine{}}
	f.types.Set("ask", &settings.TrackType{Engine: "claude", Model: "sonnet", Effort: "max"})
	for _, c := range []struct {
		engine, model, want, effort string
	}{
		{"cursor", "gpt-5", "gpt-5", ""},
		{"cursor", "", "", ""},
		{"claude", "", "opus", "max"},
		{"claude", "haiku", "haiku", "max"},
	} {
		got, err := f.svc.Create(ctx, Request{Kind: track.Ask, Prompt: "Why", Engine: c.engine, Model: c.model}, func(string) {})
		if err != nil {
			t.Fatalf("%s %q: %v", c.engine, c.model, err)
		}
		if got.Track.Engine != c.engine || got.Track.Model != c.want || got.Track.Effort != c.effort {
			t.Errorf("picked %s %q, runs on %s %q %q; want %q %q", c.engine, c.model, got.Track.Engine, got.Track.Model, got.Track.Effort, c.want, c.effort)
		}
	}

	f.engines.Cursor = nil
	_, err := f.svc.Create(ctx, Request{Kind: track.Ask, Prompt: "Why", Engine: "cursor"}, func(string) {})
	if err == nil || err.Error() != "Add Cursor on the Engines tab, or pick another agent." {
		t.Errorf("a picked agent that isn't added: %v", err)
	}
}

func TestCreateKinds(t *testing.T) {
	doc := filepath.Join(t.TempDir(), "spec.md")
	if err := os.WriteFile(doc, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f := newFixture(t)
	f.engines = settings.Engines{Cursor: &settings.Engine{Auto: new(bool)}}
	got, err := f.svc.Create(context.Background(), Request{
		Kind: track.Doc, Document: doc, Repos: []string{"web"}, Prompt: "Review it", Opinion: true, Terminal: true,
	}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	tr := got.Track
	if tr.Engine != "cursor" || tr.Name != "spec" || tr.Candor != track.DefaultCandor || !tr.Opinion || tr.ClaimCheck || tr.Terminal {
		t.Errorf("doc track = %+v", tr)
	}
	if tr.Repos[0].Worktree != "" || f.engine.spec.Auto || f.engine.spec.Program != "agent" {
		t.Errorf("doc repos %+v, spec %+v", tr.Repos, f.engine.spec)
	}

	got, err = f.svc.Create(context.Background(), Request{
		Kind: track.Review, Repos: []string{"api"}, ReviewRef: " https://github.com/acme/api/pull/7 ", Candor: 1,
	}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	if tr := got.Track; tr.ReviewRef != "https://github.com/acme/api/pull/7" || tr.Candor != 1 || tr.Document != "" {
		t.Errorf("review track = %+v", tr)
	}
}

func TestWindowNames(t *testing.T) {
	f := newFixture(t)
	f.windows.windows = []trackwin.Info{{Number: 1, Window: "@1", Name: "fix-login"}}
	tr := track.Track{ID: "20260928-101500-abc123", Name: "Fix login"}
	first, release, err := f.svc.claimName(tr)
	if err != nil || first != "fix-login-2" {
		t.Fatalf("first = %q, %v; want the -2 of an open window", first, err)
	}
	second, _, _ := f.svc.claimName(tr)
	if second != "fix-login-3" {
		t.Errorf("second = %q; want the -3, while -2 is being created", second)
	}
	release()
	if third, _, _ := f.svc.claimName(tr); third != "fix-login-2" {
		t.Errorf("after release = %q; want the -2 again", third)
	}
	review := track.Track{ID: tr.ID, Kind: track.Review, ReviewRef: "https://github.com/acme/api/pull/7", Prompt: "Check the cache"}
	if name, _, _ := f.svc.claimName(review); name != "review-pr-7" {
		t.Errorf("review = %q; want it named after the PR", name)
	}
}

func TestSweepAndEnd(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	var ids []string
	for _, prompt := range []string{"one", "two", "three"} {
		got, err := f.svc.Create(ctx, Request{Kind: track.Ask, Prompt: prompt}, func(string) {})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, got.Track.ID)
	}

	if err := f.svc.End(ctx, ids[0]); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.windows.closed, []string{"@one"}) {
		t.Errorf("End closed %v", f.windows.closed)
	}
	// The user closes two's window.
	f.windows.windows = slices.DeleteFunc(f.windows.windows, func(in trackwin.Info) bool { return in.Name == "two" })
	if err := f.svc.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.windows.endedHidden, []string{ids[1]}) {
		t.Errorf("the hidden panes ended for %v, want two's, whose window went", f.windows.endedHidden)
	}
	listed, err := f.svc.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 3 || listed[0].ID != ids[2] || listed[0].Window != "@three" {
		t.Fatalf("listed = %+v, want three open, then the ended ones", listed)
	}
	for _, l := range listed[1:] {
		if l.Open() || l.Window != "" || l.Number != 0 {
			t.Errorf("ended track listed as %+v", l)
		}
	}
	if saved := f.saved(t); len(saved) != 1 {
		t.Errorf("open in the database: %d, want 1", len(saved))
	}
}
