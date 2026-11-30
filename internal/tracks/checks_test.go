package tracks

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/tmux"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/trackwin"
)

func TestPlanChecks(t *testing.T) {
	lint := RepoCheck{Repo: "web", Name: "lint", Command: "pnpm lint"}
	test := RepoCheck{Repo: "web", Name: "test", Command: "pnpm test {args}", TakesArgs: true}
	apiTest := RepoCheck{Repo: "api", Name: "test", Command: "go test ./... {args}", TakesArgs: true}
	all := []RepoCheck{lint, test, apiTest}
	for _, c := range []struct {
		name, repo string
		args       []string
		want       []string // the commands planned
		problem    string
	}{
		{"", "", nil, []string{"pnpm lint", "pnpm test ", "go test ./... "}, ""},
		{"test", "", nil, []string{"pnpm test ", "go test ./... "}, ""},
		{"test", "", []string{"-run", "X"}, []string{"pnpm test '-run' 'X'", "go test ./... '-run' 'X'"}, ""},
		{"test", "api", []string{"./a"}, []string{"go test ./... './a'"}, ""},
		{"", "web", nil, []string{"pnpm lint", "pnpm test "}, ""},
		{"lint", "", []string{"x"}, nil, "takes no arguments"},
		{"", "", []string{"x"}, nil, "Arguments go to one check"},
		{"e2e", "", nil, nil, "no check e2e. Its checks: lint, test."},
		{"lint", "api", nil, nil, "Repo api has no check lint. Its checks: test."},
		{"test", "docs", nil, nil, "no checks in a repo named docs"},
	} {
		got, err := planChecks(all, c.name, c.repo, c.args)
		var commands []string
		for _, p := range got {
			commands = append(commands, p.command)
		}
		switch {
		case c.problem != "" && (err == nil || !strings.Contains(err.Error(), c.problem)):
			t.Errorf("planChecks(%q, %q, %q) = %q, %v; want a problem with %q", c.name, c.repo, c.args, commands, err, c.problem)
		case c.problem == "" && (err != nil || !slices.Equal(commands, c.want)):
			t.Errorf("planChecks(%q, %q, %q) = %q, %v; want %q", c.name, c.repo, c.args, commands, err, c.want)
		}
	}
	if _, err := planChecks(nil, "", "", nil); err == nil || !strings.Contains(err.Error(), "Repositories tab") {
		t.Errorf("no checks: %v; want where to add them", err)
	}
}

func TestOnlyWorkTracksRunChecks(t *testing.T) {
	for _, c := range []struct {
		kind track.Kind
		want string
	}{
		{track.Work, ""},
		{track.Review, "someone else's"},
		{track.Ask, "this is an ask track"},
		{track.Plan, "this is a plan track"},
		{track.Doc, "this is a doc track"},
	} {
		got := checkKindProblem(track.Track{Kind: c.kind})
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("checkKindProblem(%s) = %q; want %q", c.kind, got, c.want)
		}
	}
}

// fakeChecks keeps check panes per window; a test ends their runs.
type fakeChecks struct {
	mu     sync.Mutex
	panes  map[string][]tmux.Pane
	added  []trackwin.Process
	dirs   []string
	closed []string
}

func (f *fakeChecks) Panes(window string) ([]tmux.Pane, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.panes[window]), nil
}

func (f *fakeChecks) AddCheck(window, dir string, p trackwin.Process, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.panes == nil {
		f.panes = map[string][]tmux.Pane{}
	}
	f.added, f.dirs = append(f.added, p), append(f.dirs, dir)
	id := "%" + string(rune('a'+len(f.added)))
	f.panes[window] = append(f.panes[window], tmux.Pane{ID: id, Role: trackwin.RoleCheck, Title: p.Title, Key: key})
	return nil
}

func (f *fakeChecks) ClosePane(pane string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = append(f.closed, pane)
	for w, panes := range f.panes {
		f.panes[w] = slices.DeleteFunc(panes, func(p tmux.Pane) bool { return p.ID == pane })
	}
	return nil
}

func (f *fakeChecks) StopPane(p tmux.Pane) error { return f.ClosePane(p.ID) }

func (f *fakeChecks) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.added)
}

// withChecks gives the fixture's repo api checks and a Work track in it,
// with fake check panes.
func withChecks(t *testing.T, f *fixture, kind track.Kind) (track.Track, store.Repo, *fakeChecks) {
	t.Helper()
	ctx := context.Background()
	repos, err := f.store.Repos(ctx)
	if err != nil {
		t.Fatal(err)
	}
	api := repos[0]
	api.Checks = []store.Check{{Name: "lint", Command: "pnpm lint"}, {Name: "test", Command: "pnpm test {args}"}}
	if api, err = f.store.UpdateRepo(ctx, api); err != nil {
		t.Fatal(err)
	}
	checks := &fakeChecks{}
	f.svc.Checkers = checks
	req := Request{Kind: kind, Repos: []string{"api"}, Prompt: "go"}
	if kind == track.Review {
		req.ReviewRef = "feat/x"
	}
	got, err := f.svc.Create(ctx, req, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	return got.Track, api, checks
}

// finish ends the run of check name, the nth pane added, as its pane
// would: its output and exit code left behind, the pane closed on
// success. It may run in a goroutine of its own.
func finish(t *testing.T, f *fixture, checks *fakeChecks, tr track.Track, api store.Repo, name string, nth int, output string, code int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for checks.count() < nth || !paneOpen(checks, "api/"+name) {
		if time.Now().After(deadline) {
			t.Errorf("check %s never started", name)
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	log := f.svc.checkLog(tr.ID, RepoCheck{Name: name, repoID: api.ID})
	if err := os.WriteFile(log, []byte(output), 0o600); err != nil {
		t.Error(err)
	}
	if err := os.WriteFile(checkExit(log), []byte{byte('0' + code), '\n'}, 0o600); err != nil {
		t.Error(err)
	}
	if code == 0 {
		checks.closeAll("api/" + name)
	}
}

// closeAll closes the check panes with key, or all for "".
func (f *fakeChecks) closeAll(key string) {
	f.mu.Lock()
	var ids []string
	for _, panes := range f.panes {
		for _, p := range panes {
			if key == "" || p.Key == key {
				ids = append(ids, p.ID)
			}
		}
	}
	f.mu.Unlock()
	for _, id := range ids {
		_ = f.ClosePane(id)
	}
}

func paneOpen(checks *fakeChecks, key string) bool {
	checks.mu.Lock()
	defer checks.mu.Unlock()
	for _, panes := range checks.panes {
		if _, ok := checkPane(panes, key); ok {
			return true
		}
	}
	return false
}

func fastChecks(t *testing.T) {
	was := checkPoll
	checkPoll = 5 * time.Millisecond
	t.Cleanup(func() { checkPoll = was })
}

func TestRunChecks(t *testing.T) {
	fastChecks(t)
	f := newFixture(t)
	tr, api, checks := withChecks(t, f, track.Work)
	ctx := context.Background()
	if want := []agents.RepoCheck{{Repo: "api", Name: "lint"}, {Repo: "api", Name: "test", TakesArgs: true}}; !slices.Equal(f.engine.spec.Checks, want) {
		t.Errorf("the agent's spec has checks %+v; want %+v", f.engine.spec.Checks, want)
	}

	go finish(t, f, checks, tr, api, "test", 1, "ok 1\nok 2\n", 0)
	got, err := f.svc.RunChecks(ctx, tr.ID, "test", "", []string{"a b"})
	if err != nil {
		t.Fatal(err)
	}
	r := got[0]
	if len(got) != 1 || r.State != CheckPassed || r.Code != 0 || r.Command != "pnpm test 'a b'" || !slices.Equal(r.Tail, []string{"ok 1", "ok 2"}) {
		t.Fatalf("RunChecks(test) = %+v; want test passed with its tail", got)
	}
	if !strings.HasPrefix(r.Log, f.svc.HooksDir) || checks.dirs[0] != tr.Repos[0].Worktree || checks.added[0].Title != "check · test" {
		t.Errorf("log %s, pane %+v in %s; want the log in the hooks folder, the pane in the worktree", r.Log, checks.added[0], checks.dirs[0])
	}
	if !strings.Contains(checks.added[0].Command, "unset TRACKS_AGENT_TOKEN") {
		t.Error("the check's pane keeps the agent's token")
	}

	// Each check of all runs in turn; a failure doesn't stop the rest.
	go func() {
		finish(t, f, checks, tr, api, "lint", 2, "error: x\n", 2)
		finish(t, f, checks, tr, api, "test", 3, "ok\n", 0)
	}()
	got, err = f.svc.RunChecks(ctx, tr.ID, "", "", nil)
	if err != nil || len(got) != 2 || got[0].State != CheckFailed || got[0].Code != 2 || got[1].State != CheckPassed {
		t.Fatalf("RunChecks() = %+v, %v; want lint failed with 2, then test passed", got, err)
	}
	if !paneOpen(checks, "api/lint") {
		t.Error("the failed check's pane should stay open")
	}
	go finish(t, f, checks, tr, api, "lint", 4, "", 0)
	if _, err := f.svc.RunChecks(ctx, tr.ID, "lint", "", nil); err != nil || !slices.Contains(checks.closed, "%c") {
		t.Errorf("running lint again: %v, closed %v; want the failed pane closed first", err, checks.closed)
	}
}

func TestASecondRunWaitsOrIsRefused(t *testing.T) {
	fastChecks(t)
	f := newFixture(t)
	tr, api, checks := withChecks(t, f, track.Work)
	ctx := context.Background()

	first := make(chan []CheckResult)
	go func() {
		got, _ := f.svc.RunChecks(ctx, tr.ID, "test", "", []string{"x"})
		first <- got
	}()
	for checks.count() == 0 {
		time.Sleep(time.Millisecond)
	}
	_, err := f.svc.RunChecks(ctx, tr.ID, "test", "", []string{"y"})
	if err == nil || !strings.Contains(err.Error(), "already running in this track, as: pnpm test 'x'") {
		t.Errorf("other arguments while it runs: %v; want it refused", err)
	}
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := f.svc.RunChecks(gone, tr.ID, "test", "", []string{"x"}); !errors.Is(err, context.Canceled) {
		t.Errorf("a caller that left: %v", err)
	}
	second := make(chan []CheckResult)
	go func() {
		got, _ := f.svc.RunChecks(ctx, tr.ID, "test", "", []string{"x"})
		second <- got
	}()
	time.Sleep(20 * time.Millisecond)
	finish(t, f, checks, tr, api, "test", 1, "ok\n", 0)
	a, b := <-first, <-second
	if checks.count() != 1 || a[0].State != CheckPassed || a[0].Joined || !b[0].Joined || b[0].State != CheckPassed {
		t.Errorf("first %+v, second %+v, %d panes; want one run, the second joining it", a, b, checks.count())
	}
}

func TestAChecksEndWithoutItsExitCode(t *testing.T) {
	fastChecks(t)
	f := newFixture(t)
	tr, _, checks := withChecks(t, f, track.Work)
	ctx := context.Background()

	go func() {
		for checks.count() == 0 {
			time.Sleep(time.Millisecond)
		}
		checks.closeAll("")
	}()
	got, err := f.svc.RunChecks(ctx, tr.ID, "lint", "", nil)
	if err != nil || got[0].State != CheckGone {
		t.Errorf("a pane closed under the check: %+v, %v; want it stopped", got, err)
	}

	was := checkTimeout
	checkTimeout = 30 * time.Millisecond
	defer func() { checkTimeout = was }()
	got, err = f.svc.RunChecks(ctx, tr.ID, "lint", "", nil)
	if err != nil || got[0].State != CheckTimedOut || paneOpen(checks, "api/lint") {
		t.Errorf("a check over its time: %+v, %v; want it timed out and its pane closed", got, err)
	}
}

func TestChecksRefuseOtherKinds(t *testing.T) {
	f := newFixture(t)
	tr, _, checks := withChecks(t, f, track.Review)
	if _, err := f.svc.RunChecks(context.Background(), tr.ID, "lint", "", nil); err == nil || !strings.Contains(err.Error(), "Review tracks") {
		t.Errorf("a Review track: %v; want it refused", err)
	}
	if _, err := f.svc.Checks(context.Background(), tr.ID); err == nil {
		t.Error("a Review track listed its checks")
	}
	if checks.count() != 0 {
		t.Error("a Review track started a check")
	}
	if f.engine.spec.Checks != nil {
		t.Errorf("a Review track's agent is told of checks: %+v", f.engine.spec.Checks)
	}
}

func TestPaneRunning(t *testing.T) {
	for _, c := range []struct {
		pane tmux.Pane
		want bool
	}{
		{tmux.Pane{Role: trackwin.RoleCheck, State: "running"}, true},
		{tmux.Pane{Role: trackwin.RoleCheck}, true},
		{tmux.Pane{Role: trackwin.RoleCheck, State: "failed 3"}, false},
		{tmux.Pane{Role: trackwin.RoleDevServer, State: "running"}, true},
		{tmux.Pane{Role: trackwin.RoleDevServer, State: "exited 1"}, false},
	} {
		if got := paneRunning(c.pane); got != c.want {
			t.Errorf("paneRunning(%+v) = %v; want %v", c.pane, got, c.want)
		}
	}
}
