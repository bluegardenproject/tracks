package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/bluegardenproject/tracks/apps/core/internal/team"
	"github.com/bluegardenproject/tracks/packages/protocol"
)

func (c *service) endParticipant(s *session) (protocol.Reply, error) {
	var reply protocol.Reply
	main := s
	if s.Main != "" {
		main = c.lookup(s.Main)
		if main == nil {
			return reply, errors.New("missing Main Track")
		}
	}
	main.teamMu.Lock()
	defer main.teamMu.Unlock()
	if c.lookup(s.ID) != s {
		return reply, errors.New("session stopped")
	}
	t, err := c.readTeam(main.ID)
	if err != nil {
		return reply, err
	}
	if s != main {
		if t == nil {
			return reply, errors.New("missing team")
		}
		a := assignment(t, s.Assignment)
		if a == nil || a.Session != s.ID {
			return reply, errors.New("unknown assignment")
		}
		return c.release(t, a)
	}
	if t != nil {
		for _, a := range t.Assignments {
			if a.Session != "" || a.State == team.StateQueued {
				return reply, errors.New("end participants and cancel queued assignments in Platform first")
			}
		}
		if len(team.Pending(t)) > 0 {
			return reply, errors.New("answer pending decisions in Platform first")
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return c.endTrack(s, filepath.Join(c.dir, s.ID))
}

func (c *service) release(t *protocol.Team, a *protocol.Assignment) (protocol.Reply, error) {
	var reply protocol.Reply
	s := c.lookup(a.Session)
	if s == nil || s.Main != t.Main || s.Assignment != a.ID {
		return reply, errors.New("participant unavailable")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	path := filepath.Join(c.dir, s.ID)
	dir := filepath.Join(c.dir, "trains", s.ID)
	if s.Track != nil {
		dir = s.Track.Dir
	}
	var err error
	switch {
	case s.State == "interrupted":
		if _, err := os.Lstat(dir); !errors.Is(err, os.ErrNotExist) {
			return reply, fmt.Errorf("stop unconfirmed; save and move the workspace before forgetting %s", dir)
		}
		err = c.retire(s, path)
	case s.Track != nil:
		reply, err = c.endTrack(s, path)
	default:
		err = c.endTrain(s, path, dir)
	}
	if err != nil {
		return reply, err
	}
	_ = os.Remove(c.briefPath(s.ID))
	a.Session = ""
	if a.State == team.StateReported || a.State == team.StateRunning {
		a.State, a.Problem = team.StateFailed, "ended before acceptance"
	}
	return reply, c.saveTeam(t)
}

func (c *service) endTrain(s *session, path, dir string) error {
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) && s.ExitCode != nil {
		return c.retire(s, path)
	}
	if err != nil || !info.IsDir() {
		return fmt.Errorf("expected the original Train directory: %s", dir)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) > 0 {
		return fmt.Errorf("save or move Train files before ending: %s", dir)
	}
	if err := c.finish(s, path); err != nil {
		return err
	}
	if err := os.Remove(dir); err != nil {
		return fmt.Errorf("check Train files: %w", err)
	}
	return c.retire(s, path)
}
