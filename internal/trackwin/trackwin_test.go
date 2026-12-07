package trackwin_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/tmux"
	"github.com/bluegardenproject/tracks/internal/tmux/tmuxtest"
	"github.com/bluegardenproject/tracks/internal/trackwin"
)

func TestOpenAndAddTerminal(t *testing.T) {
	c := tmux.New(tmuxtest.Socket(t))
	dir := t.TempDir()
	conf := filepath.Join(dir, "tmux.conf")
	if err := (tmux.Conf{DefaultTerminal: "screen-256color", Command: "true"}).Write(conf); err != nil {
		t.Fatal(err)
	}
	if err := c.NewSession(conf, "tracks", "Tracks", "sleep 60"); err != nil {
		t.Fatal(err)
	}

	w, err := trackwin.Open(c, "tracks", trackwin.Spec{
		Name:       "api-auth",
		Dir:        dir,
		Agent:      trackwin.Process{Title: "agent", Command: "sleep 60"},
		Terminals:  1,
		DevServers: []trackwin.Process{{Title: "web:3000", Command: "sleep 60"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	panes := mustPanes(t, c, w.ID)
	if len(panes) != 3 {
		t.Fatalf("got %d panes, want agent + terminal + dev server", len(panes))
	}
	agent := byRole(panes, trackwin.RoleAgent)
	if agent.Left != 0 || agent.Title != "agent" {
		t.Errorf("agent pane = %+v, want leftmost with title agent", agent)
	}
	width := agent.Width + 1 + byRole(panes, trackwin.RoleTerminal).Width
	if col := byRole(panes, trackwin.RoleTerminal).Width; col < width*25/100 || col > width*35/100 {
		t.Errorf("right column is %d of %d columns, want about %d%%", col, width, trackwin.ColumnPercent)
	}
	if dev := byRole(panes, trackwin.RoleDevServer); dev.Title != "web:3000" {
		t.Errorf("dev-server title = %q", dev.Title)
	}

	if _, err := trackwin.AddTerminal(c, w.ID); err != nil {
		t.Fatal(err)
	}
	panes = mustPanes(t, c, w.ID)
	if len(panes) != 4 {
		t.Fatalf("got %d panes after AddTerminal, want 4", len(panes))
	}
	var heights []int
	for _, p := range panes {
		if p.Role != trackwin.RoleAgent {
			heights = append(heights, p.Height)
		}
	}
	for _, h := range heights {
		if h < heights[0]-1 || h > heights[0]+1 {
			t.Errorf("column heights %v are not even", heights)
			break
		}
	}

	if _, err := trackwin.AddTerminal(c, "tracks:0"); !errors.Is(err, trackwin.ErrNotTrackWindow) {
		t.Errorf("AddTerminal on the Tracks window: err = %v, want ErrNotTrackWindow", err)
	}
}

func mustPanes(t *testing.T, c *tmux.Client, window string) []tmux.Pane {
	t.Helper()
	panes, err := c.ListPanes(window)
	if err != nil {
		t.Fatal(err)
	}
	return panes
}

func byRole(panes []tmux.Pane, role string) tmux.Pane {
	for _, p := range panes {
		if p.Role == role {
			return p
		}
	}
	return tmux.Pane{}
}

func TestRespawn(t *testing.T) {
	c := tmux.New(tmuxtest.Socket(t))
	dir := t.TempDir()
	conf := filepath.Join(dir, "tmux.conf")
	if err := (tmux.Conf{DefaultTerminal: "screen-256color", Command: "true"}).Write(conf); err != nil {
		t.Fatal(err)
	}
	if err := c.NewSession(conf, "tracks", "Tracks", "sleep 60"); err != nil {
		t.Fatal(err)
	}
	w, err := trackwin.Open(c, "tracks", trackwin.Spec{
		Track: "t1", Name: "rate-bug", Kind: "plan", Repo: "api", Dir: dir,
		Agent: trackwin.Process{Title: "Claude Code", Command: "sleep 60"},
	})
	if err != nil {
		t.Fatal(err)
	}
	before := mustPanes(t, c, w.ID)

	worktree := t.TempDir()
	got, err := trackwin.Respawn(c, w.ID, trackwin.Spec{
		Track: "t1", Name: "rate-bug", Kind: "work", Repo: "api,web", Dir: worktree,
		Agent: trackwin.Process{Title: "Claude Code", Command: "pwd > " + filepath.Join(dir, "pwd") + "; sleep 60"},
	})
	if err != nil {
		t.Fatal(err)
	}
	after := mustPanes(t, c, w.ID)
	if got.ID != w.ID || got.Agent != w.Agent || len(after) != len(before) {
		t.Errorf("respawned %+v with panes %+v; want the same window and agent pane", got, after)
	}
	var ran []byte
	for range 50 {
		if ran, err = os.ReadFile(filepath.Join(dir, "pwd")); err == nil && len(ran) > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if real, _ := filepath.EvalSymlinks(worktree); strings.TrimSpace(string(ran)) != real && strings.TrimSpace(string(ran)) != worktree {
		t.Errorf("the agent started in %q, want %s", ran, worktree)
	}
	infos, err := trackwin.List(c, "tracks")
	if err != nil || len(infos) != 1 {
		t.Fatalf("windows %+v, %v", infos, err)
	}
	if in := infos[0]; in.Kind != "work" || in.Repo != "api,web" || in.Dir != worktree || in.Track != "t1" {
		t.Errorf("window is %+v; want it on the work track's worktree", in)
	}
}

func TestAgentExit(t *testing.T) {
	c := tmux.New(tmuxtest.Socket(t))
	dir := t.TempDir()
	conf := filepath.Join(dir, "tmux.conf")
	if err := (tmux.Conf{DefaultTerminal: "screen-256color", Command: "true"}).Write(conf); err != nil {
		t.Fatal(err)
	}
	if err := c.NewSession(conf, "tracks", "Tracks", "sleep 60"); err != nil {
		t.Fatal(err)
	}
	failing := agents.Wrapper{TrackID: "t1"}.Command(agents.NewLine("sh").Arg("-c").Arg("exit 3").Build())
	w, err := trackwin.Open(c, "tracks", trackwin.Spec{
		Track: "t1", Name: "rate-bug", Kind: "work", Dir: dir,
		Agent: trackwin.Process{Title: "Claude Code", Command: "SHELL=/bin/sh " + failing},
	})
	if err != nil {
		t.Fatal(err)
	}
	exit := func() string {
		infos, err := trackwin.List(c, "tracks")
		if err != nil || len(infos) != 1 {
			t.Fatalf("windows %+v, %v", infos, err)
		}
		return infos[0].Exit
	}
	for range 100 {
		if exit() != "" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if got := exit(); got != "3" {
		t.Fatalf("exit = %q, want the agent's 3", got)
	}
	if panes := mustPanes(t, c, w.ID); len(panes) != 1 {
		t.Errorf("panes %+v; the agent's pane should stay, at a shell", panes)
	}

	if _, err := trackwin.Respawn(c, w.ID, trackwin.Spec{
		Track: "t1", Name: "rate-bug", Kind: "work", Dir: dir, Agent: trackwin.Process{Title: "Claude Code", Command: "sleep 60"},
	}); err != nil {
		t.Fatal(err)
	}
	if got := exit(); got != "" {
		t.Errorf("exit = %q after a respawn, want it cleared", got)
	}
}

// A first prompt far past what tmux takes in a pane's command reaches
// the agent whole, through its file.
func TestLongPromptOpensAWindow(t *testing.T) {
	c := tmux.New(tmuxtest.Socket(t))
	dir := t.TempDir()
	conf := filepath.Join(dir, "tmux.conf")
	if err := (tmux.Conf{DefaultTerminal: "screen-256color", Command: "true"}).Write(conf); err != nil {
		t.Fatal(err)
	}
	if err := c.NewSession(conf, "tracks", "Tracks", "sleep 60"); err != nil {
		t.Fatal(err)
	}
	prompt := strings.Repeat("A long task line with 'quotes' and $dollars.\n", 1000)
	file := filepath.Join(dir, "prompt.md")
	if err := agents.WritePrompt(file, prompt); err != nil {
		t.Fatal(err)
	}
	got := filepath.Join(dir, "arg")
	program := filepath.Join(dir, "fake")
	if err := os.WriteFile(program, []byte("#!/bin/sh\nprintf %s \"$1\" > "+got+".part && mv "+got+".part "+got+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	line := agents.NewLine(program)
	line.PromptArg(file)
	command := agents.Wrapper{TrackID: "t1"}.Command(line.Build())
	if len(command) > 1000 {
		t.Fatalf("the command is %d bytes: the prompt isn't in the file", len(command))
	}
	if _, err := trackwin.Open(c, "tracks", trackwin.Spec{
		Track: "t1", Name: "long", Kind: "work", Dir: dir,
		Agent: trackwin.Process{Title: "Claude Code", Command: "SHELL=/bin/sh " + command},
	}); err != nil {
		t.Fatal(err)
	}
	var arg []byte
	var err error
	for range 100 {
		if arg, err = os.ReadFile(got); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil || string(arg) != prompt {
		t.Errorf("the agent got %d bytes, %v; want the prompt's %d", len(arg), err, len(prompt))
	}
}
