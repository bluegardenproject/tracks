package core

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/bluegardenproject/tracks/apps/core/internal/supervisor"
	"github.com/bluegardenproject/tracks/apps/core/internal/team"
	"github.com/bluegardenproject/tracks/packages/protocol"
)

func assignment(t *protocol.Team, id string) *protocol.Assignment {
	for i := range t.Assignments {
		if t.Assignments[i].ID == id {
			return &t.Assignments[i]
		}
	}
	return nil
}

// A team has one writer at a time, including when a session is being
// retired. Never hold a PTY's mutex while waiting for its Main Track.
func (c *service) collaborate(req protocol.Request) (protocol.Reply, error) {
	var reply protocol.Reply
	main := c.lookup(req.ID)
	if main == nil || main.Main != "" || main.Track == nil {
		return reply, errors.New("select a Main Track")
	}
	main.teamMu.Lock()
	defer main.teamMu.Unlock()
	if c.lookup(req.ID) != main {
		return reply, errors.New("Main Track ended")
	}
	var cmd protocol.TeamCommand
	if req.Team != nil {
		cmd = *req.Team
	}
	sender := team.User
	if cmd.Key != "" {
		id, who, err := c.db.Participant(main.ID, cmd.Key)
		if err != nil {
			return reply, err
		}
		if !c.live(id) {
			return reply, errors.New("sending participant is not running")
		}
		sender = who
		cmd.Key = ""
	}
	t, err := c.readTeam(main.ID)
	if err != nil {
		return reply, err
	}
	switch req.Op {
	case "team_get":
		return protocol.Reply{Team: t}, nil
	case "team_enable":
		if sender != team.User || !c.live(main.ID) {
			return reply, errors.New("only the user can enable delegation on a running Main Track")
		}
		t = &protocol.Team{Main: main.ID, Limit: 3, Budget: 8}
		if err := c.db.EnableTeam(t); err != nil {
			return reply, err
		}
		return protocol.Reply{Team: t}, nil
	}
	if t == nil {
		return reply, errors.New("enable delegation in Platform first")
	}
	switch req.Op {
	case "team_dispatch":
		if sender != team.Main && sender != team.User {
			return reply, errors.New("only Main or the user can dispatch")
		}
		if !c.live(main.ID) {
			return reply, errors.New("Main Track is not running")
		}
	case "team_release":
		a := assignment(t, cmd.Assignment)
		if sender != team.Main || a == nil || a.Session == "" ||
			(a.State != team.StateAccepted && a.State != team.StateFailed && a.State != team.StateCancelled) {
			return reply, errors.New("Main may release only a settled participant")
		}
		if _, err := c.release(t, a); err != nil {
			return reply, err
		}
	default:
		if err := c.applyTeam(t, sender, req.Op, cmd); err != nil {
			return reply, err
		}
	}
	switch req.Op {
	case team.OpPlan, team.OpAccept, "team_release", "team_dispatch":
		if err := c.dispatch(main, t); err != nil {
			return reply, fmt.Errorf("dispatch interrupted; inspect team get before continuing: %w", err)
		}
	}
	return protocol.Reply{Team: t}, nil
}

func (c *service) applyTeam(t *protocol.Team, sender, op string, cmd protocol.TeamCommand) error {
	if op == team.OpReport {
		a := assignment(t, sender)
		if a == nil || a.State != team.StateRunning {
			return errors.New("only a running assignment owner can report")
		}
		rev, err := c.candidate(a)
		if err != nil {
			return err
		}
		cmd.Revision = rev
	}
	if err := team.Apply(t, sender, op, cmd); err != nil {
		return err
	}
	if op == team.OpAccept {
		a := assignment(t, cmd.Assignment)
		rev, err := c.candidate(a)
		if err != nil {
			return err
		}
		if rev != a.Revision {
			return errors.New("assignment changed since its report; evidence is stale")
		}
	}
	return c.saveTeam(t)
}

func (c *service) saveTeam(t *protocol.Team) error {
	return c.db.SaveTeam(t, len(team.Pending(t)))
}

func (c *service) live(id string) bool {
	s := c.lookup(id)
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ExitCode != nil || s.State == "stopped" {
		return false
	}
	_, code, err := supervisor.Call(filepath.Join(c.dir, id), "status", protocol.Request{})
	return c.observe(s, code, err) == nil && s.State == "running"
}

func (c *service) readTeam(main string) (*protocol.Team, error) {
	t, err := c.db.Team(main)
	if t == nil || err != nil {
		return t, err
	}
	changed := false
	for i := range t.Assignments {
		a := &t.Assignments[i]
		if a.Session == "" {
			continue
		}
		s := c.lookup(a.Session)
		if s == nil {
			// Core may have stopped between removing a session and recording
			// the release. Never dispatch that assignment a second time.
			a.Session = ""
			changed = true
			if a.State == team.StateReported || a.State == team.StateRunning {
				a.State, a.Problem = team.StateFailed, "participant no longer available"
			}
			continue
		}
		if a.State != team.StateRunning || c.live(s.ID) {
			continue
		}
		s.mu.Lock()
		state := s.State
		s.mu.Unlock()
		if state == "interrupted" || state == "exited" {
			a.State, a.Problem = team.StateFailed, fmt.Sprintf("participant %s without reporting", state)
			changed = true
		}
	}
	if changed {
		err = c.saveTeam(t)
	}
	return t, err
}

func (c *service) candidate(a *protocol.Assignment) (string, error) {
	s := c.lookup(a.Session)
	if s == nil || s.Assignment != a.ID {
		return "", errors.New("missing assignment owner")
	}
	if a.Role == team.RoleTrain {
		return a.Base, nil
	}
	if s.Track == nil {
		return "", errors.New("missing assignment worktree")
	}
	if err := checkWorktree(s.Track); err != nil {
		return "", fmt.Errorf("report needs a clean Side Track: %w", err)
	}
	return git(s.Track.Dir, "rev-parse", "--verify", "HEAD^{commit}")
}
