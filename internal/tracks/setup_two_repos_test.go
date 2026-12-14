package tracks

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/internal/tmux"
	"github.com/bluegardenproject/tracks/internal/tmux/tmuxtest"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/trackwin"
)

// TestWaitSetupRunsEveryRepo runs two repos' setups in real panes:
// WaitSetup starts both and returns once both are done.
func TestWaitSetupRunsEveryRepo(t *testing.T) {
	f := newFixture(t)
	dir := t.TempDir()
	f.worktrees.root = filepath.Join(dir, "wt")
	withSetup(t, f, "api", "sleep 1 && touch ran", false)
	withSetup(t, f, "web", "sleep 1 && touch ran", false)
	ctx := context.Background()
	got, err := f.svc.Create(ctx, Request{Kind: track.Work, Repos: []string{"api", "web"}, Prompt: "go"}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}

	c := tmux.New(tmuxtest.Socket(t))
	conf := filepath.Join(dir, "tmux.conf")
	if err := (tmux.Conf{DefaultTerminal: "screen-256color", Command: "true"}).Write(conf); err != nil {
		t.Fatal(err)
	}
	if err := c.NewSession(conf, "tracks", "Tracks", "sleep 60"); err != nil {
		t.Fatal(err)
	}
	w, err := trackwin.Open(c, "tracks", trackwin.Spec{Track: got.Track.ID, Name: "t1", Dir: dir, Agent: trackwin.Process{Title: "agent", Command: "sleep 60"}})
	if err != nil {
		t.Fatal(err)
	}
	f.windows.windows = []trackwin.Info{{Track: got.Track.ID, Window: w.ID}}

	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	// Like the daemon, it returns only once the setup is recorded.
	fake := "#!/bin/sh\nif [ \"$1 $2\" = \"setup done\" ]; then\n  touch '" + dir + "/done-'\"$4\"\n" +
		"  while [ ! -e '" + dir + "/ack-'\"$4\" ]; do sleep 0.05; done\nfi\nexit 0\n"
	if err := os.WriteFile(filepath.Join(bin, "tracks"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	f.svc.SocketDir, f.svc.BinDir = dir, bin
	f.svc.Setups = TmuxWindows{Tmux: c, Session: "tracks"}

	stop, stopped := make(chan struct{}), make(chan struct{})
	t.Cleanup(func() {
		close(stop)
		<-stopped
	})
	go func() {
		defer close(stopped)
		acked := map[string]bool{}
		for {
			select {
			case <-stop:
				return
			case <-time.After(50 * time.Millisecond):
			}
			for _, repo := range []string{"api", "web"} {
				if _, err := os.Stat(filepath.Join(dir, "done-"+repo)); err == nil && !acked[repo] {
					_ = f.svc.FinishSetup(ctx, got.Track.ID, repo)
					_ = os.WriteFile(filepath.Join(dir, "ack-"+repo), nil, 0o600)
					acked[repo] = true
				}
			}
		}
	}()

	wait, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	states, err := f.svc.WaitSetup(wait, got.Track.ID)
	want := []SetupRepo{{Repo: "api", State: SetupDone}, {Repo: "web", State: SetupDone}}
	if err != nil || !slices.Equal(states, want) {
		t.Errorf("WaitSetup = %+v, %v; want %+v", states, err, want)
	}
	for _, r := range got.Track.Repos {
		if _, err := os.Stat(filepath.Join(r.Worktree, "ran")); err != nil {
			t.Errorf("the setup of %s didn't run in its worktree", r.Name)
		}
	}
}
