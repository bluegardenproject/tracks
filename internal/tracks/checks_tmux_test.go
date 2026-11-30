package tracks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/internal/tmux"
	"github.com/bluegardenproject/tracks/internal/tmux/tmuxtest"
	"github.com/bluegardenproject/tracks/internal/trackwin"
)

// TestCheckPaneScript runs check panes' script in a real tmux: a
// success leaves its output and exit code and closes the pane, a
// failure keeps it open, a failed setup keeps the check from running,
// and the agent's token never reaches a check.
func TestCheckPaneScript(t *testing.T) {
	c := tmux.New(tmuxtest.Socket(t))
	dir := t.TempDir()
	conf := filepath.Join(dir, "tmux.conf")
	if err := (tmux.Conf{DefaultTerminal: "screen-256color", Command: "true"}).Write(conf); err != nil {
		t.Fatal(err)
	}
	if err := c.NewSession(conf, "tracks", "Tracks", "sleep 60"); err != nil {
		t.Fatal(err)
	}
	w, err := trackwin.Open(c, "tracks", trackwin.Spec{Track: "t1", Name: "t1", Dir: dir, Agent: trackwin.Process{Title: "agent", Command: "sleep 60"}})
	if err != nil {
		t.Fatal(err)
	}
	// A fake tracks on the pane's PATH whose setup failed.
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "tracks"), []byte("#!/bin/sh\necho 'setup of api failed'\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	s := &Service{SocketDir: dir, BinDir: bin, HooksDir: filepath.Join(dir, "hooks")}
	win := TmuxWindows{Tmux: c, Session: "tracks"}
	run := func(name, command string, setup bool) string {
		t.Helper()
		pc := plannedCheck{RepoCheck{Repo: "api", Name: name, repoID: 1, worktree: dir, setup: setup}, command}
		log := s.checkLog("t1", pc.RepoCheck)
		if err := os.MkdirAll(filepath.Dir(log), 0o700); err != nil {
			t.Fatal(err)
		}
		p := trackwin.Process{Title: "check · " + name, Command: "TRACKS_AGENT_TOKEN=secret " + s.checkCommand("t1", pc, log)}
		if err := win.AddCheck(w.ID, dir, p, pc.key()); err != nil {
			t.Fatal(err)
		}
		return log
	}
	passing := run("lint", `echo "out $TRACKS_ID"; echo "token ${TRACKS_AGENT_TOKEN-none}"; touch ran`, false)
	failing := run("test", "echo bad >&2; exit 3", false)
	blocked := run("e2e", "touch e2e-ran", true)

	deadline := time.Now().Add(20 * time.Second)
	for _, log := range []string{passing, failing, blocked} {
		for {
			if _, ok := readExit(log); ok {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("no exit code for %s", log)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	for log, want := range map[string]int{passing: 0, failing: 3, blocked: 1} {
		if code, _ := readExit(log); code != want {
			t.Errorf("%s: exit %d; want %d", filepath.Base(log), code, want)
		}
	}
	if tail, _ := readTail(passing); strings.Join(tail, "\n") != "out t1\ntoken none" {
		t.Errorf("the passing check's output %q; want its lines, without the agent's token", tail)
	}
	if tail, _ := readTail(failing); strings.Join(tail, "\n") != "bad" {
		t.Errorf("the failing check's output %q; want its stderr too", tail)
	}
	if tail, _ := readTail(blocked); !strings.Contains(strings.Join(tail, "\n"), "didn't run: the repo's setup didn't finish") {
		t.Errorf("the blocked check's output %q; want the setup's failure", tail)
	}
	if _, err := os.Stat(filepath.Join(dir, "e2e-ran")); err == nil {
		t.Error("the check ran although its setup failed")
	}

	var panes []tmux.Pane
	for time.Now().Before(deadline) {
		if panes, err = win.Panes(w.ID); err != nil {
			t.Fatal(err)
		}
		if _, open := checkPane(panes, "api/lint"); !open {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, open := checkPane(panes, "api/lint"); open {
		t.Error("the passing check's pane is still open")
	}
	if p, open := checkPane(panes, "api/test"); !open || p.State != "failed 3" {
		t.Errorf("the failing check's pane: %+v, %v; want it open with failed 3", p, open)
	}
}
