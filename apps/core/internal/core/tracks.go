package core

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/bluegardenproject/tracks/apps/core/internal/supervisor"
	"github.com/bluegardenproject/tracks/packages/protocol"
)

func agent(engine string) (string, error) {
	switch engine {
	case "claude":
		return exec.LookPath("claude")
	case "cursor":
		if path, err := exec.LookPath("agent"); err == nil {
			return path, nil
		}
		return exec.LookPath("cursor-agent")
	default:
		return "", errors.New("expected claude or cursor")
	}
}

func trackEnv(dir string) []string {
	env := []string{"PWD=" + dir}
	for _, pair := range os.Environ() {
		key, _, _ := strings.Cut(pair, "=")
		switch key {
		case "PWD", "OLDPWD", "TMUX", "TMUX_PANE", "CLAUDECODE", "CURSOR_AGENT":
			continue
		}
		if strings.HasPrefix(key, "TRACKS_") || strings.HasPrefix(key, "GIT_") {
			continue
		}
		env = append(env, pair)
	}
	return env
}

func (c *service) createTrack(req protocol.Request) (protocol.Reply, error) {
	st, err := c.station(req.StationID)
	if err != nil {
		return protocol.Reply{}, err
	}
	selected, dir, err := resolveTrack(st, req)
	if err != nil {
		return protocol.Reply{}, err
	}
	path, err := agent(selected.Engine)
	if err != nil {
		return protocol.Reply{}, err
	}
	name := strings.TrimSpace(req.Name)
	if len(name) > 128 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return protocol.Reply{}, errors.New("use a single-line name up to 128 bytes")
	}
	repo, base, err := repository(dir)
	if err != nil {
		return protocol.Reply{}, err
	}
	if req.Repository != "" && repo != req.Repository {
		return protocol.Reply{}, errors.New("registered repository root has changed")
	}
	id := rand.Text()[:idSize]
	if name == "" {
		name = filepath.Base(repo) + " · " + id[:6]
	}
	t := &protocol.Track{
		ID: id, Name: name, Engine: selected.Engine, Model: selected.Model, Repo: repo, Base: base,
		Dir: filepath.Join(c.dir, "worktrees", id), Branch: "tracks-preview/" + id,
	}
	argv := []string{path}
	if selected.Model != "" {
		argv = append(argv, "--model", selected.Model)
	}
	return c.launch(argv, t.Dir, st.ID, t)
}

func (c *service) endTrack(s *session, path string) (protocol.Reply, error) {
	var reply protocol.Reply
	if s.Track == nil {
		return reply, errors.New("use stop for a plain session")
	}
	t := s.Track
	// A previous end may have removed the tree just before Core exited.
	if _, err := os.Lstat(t.Dir); errors.Is(err, os.ErrNotExist) && s.ExitCode != nil {
		if _, err := git(t.Repo, "rev-parse", "--verify", "refs/heads/"+t.Branch); err == nil {
			reply.KeptBranch = t.Branch
		}
		return reply, c.retire(s, path)
	}
	if err := checkWorktree(t); err != nil {
		return reply, fmt.Errorf("%w: %s", err, t.Dir)
	}
	if err := c.finish(s, path); err != nil {
		return reply, err
	}
	kept, err := removeWorktree(t)
	if err != nil {
		return reply, fmt.Errorf("%w: %s", err, t.Dir)
	}
	reply.KeptBranch = kept
	return reply, c.retire(s, path)
}

// Keep the supervisor reachable until the confirmed exit is durable.
func (c *service) finish(s *session, path string) error {
	if s.ExitCode == nil {
		_, code, err := supervisor.Call(path, "finish", protocol.Request{})
		if err != nil {
			return fmt.Errorf("agent stop not confirmed: %w", err)
		}
		if code == nil {
			return errors.New("agent stop not confirmed: missing exit status")
		}
		return c.observe(s, code, nil)
	}
	return nil
}

func (c *service) retire(s *session, path string) error {
	if _, _, err := supervisor.Call(path, "stop", protocol.Request{}); err != nil && !gone(err) {
		return err
	}
	return c.forget(s)
}
