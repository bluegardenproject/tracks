package core

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/bluegardenproject/tracks/apps/core/internal/supervisor"
	"github.com/bluegardenproject/tracks/apps/core/internal/team"
	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/packages/protocol"
)

func (c *service) participantEnv(dir, station, main, key string) ([]string, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	catalogue, err := c.discovery(station)
	if err != nil {
		return nil, err
	}
	env := append(trackEnv(dir), catalogue...)
	return append(env, "TRACKS_CORE="+exe, "TRACKS_TEAM_MAIN="+main, "TRACKS_TEAM_KEY="+key), nil
}

func (c *service) dispatch(main *session, t *protocol.Team) error {
	for _, id := range team.Ready(t) {
		if !c.live(main.ID) {
			return errors.New("Main Track unavailable; check Platform before dispatching")
		}
		a := assignment(t, id)
		a.Agent = protocol.Agent{Engine: main.Track.Engine, Model: main.Track.Model}
		if err := c.startAssignment(main, t, a); err != nil {
			if a.Session != "" {
				return fmt.Errorf("%s: %w", id, err)
			}
			a.State, a.Problem = team.StateFailed, err.Error()
			if err := c.saveTeam(t); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *service) briefPath(id string) string {
	return filepath.Join(c.dir, "assignments", id+".json")
}

func writeBrief(path string, t *protocol.Team, a *protocol.Assignment) error {
	type result struct {
		ID       string `json:"id"`
		Branch   string `json:"branch,omitempty"`
		Revision string `json:"revision"`
		Evidence string `json:"evidence"`
	}
	payload := struct {
		protocol.Brief
		Base         string   `json:"base"`
		Dependencies []result `json:"dependencies,omitempty"`
		Relay        string   `json:"relay"`
		Report       string   `json:"report"`
	}{
		Brief: a.Brief, Base: a.Base,
		Relay:  `"$TRACKS_CORE" team --help`,
		Report: `echo '{"text":"<evidence>"}' | "$TRACKS_CORE" team report`,
	}
	for _, id := range a.Needs {
		dep := assignment(t, id)
		payload.Dependencies = append(payload.Dependencies, result{id, dep.Branch, dep.Revision, dep.Evidence})
	}
	var data bytes.Buffer
	enc := json.NewEncoder(&data)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(payload); err != nil {
		return err
	}
	return agents.WritePrompt(path, data.String())
}

func (c *service) startAssignment(main *session, t *protocol.Team, a *protocol.Assignment) error {
	binary, err := agent(a.Agent.Engine)
	if err != nil {
		return err
	}
	if err := checkIdentity(main.Track); err != nil {
		return err
	}
	a.Base, err = git(main.Track.Dir, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return err
	}
	id, key := rand.Text()[:idSize], rand.Text()
	s := protocol.Session{ID: id, StationID: main.StationID, State: "running", Main: main.ID, Assignment: a.ID}
	dir := filepath.Join(c.dir, "trains", id)
	if a.Role == team.RoleSide {
		trackID := rand.Text()[:idSize]
		dir = filepath.Join(c.dir, "worktrees", trackID)
		a.Branch = "tracks-preview/" + trackID
		s.Track = &protocol.Track{
			ID: trackID, Name: a.ID, Repo: main.Track.Repo, Engine: a.Agent.Engine, Model: a.Agent.Model,
			Base: a.Base, Branch: a.Branch, Dir: dir,
		}
	}
	env, err := c.participantEnv(dir, s.StationID, main.ID, key)
	if err != nil {
		return err
	}
	env = append(env, "TRACKS_ASSIGNMENT="+a.ID)
	a.State, a.Session = team.StateRunning, id
	if err := c.db.AddParticipant(s, key, t); err != nil {
		return err
	}
	file := c.briefPath(id)
	err = writeBrief(file, t, a)
	if err == nil {
		if s.Track != nil {
			err = checkout(s.Track)
		} else if err = os.MkdirAll(filepath.Dir(dir), 0700); err == nil {
			err = os.Mkdir(dir, 0700)
		}
	}
	if err == nil {
		line := agents.NewLine(binary).SetIf("--model", a.Agent.Model).PromptArg(file).Build()
		keep, launchErr := supervisor.Launch(filepath.Join(c.dir, id), []string{"/bin/sh", "-c", string(line)}, dir, env)
		if keep {
			if launchErr != nil {
				s.State = "unavailable"
			}
			c.mu.Lock()
			c.sessions[id] = &session{Session: s}
			c.mu.Unlock()
			return launchErr
		}
		err = launchErr
		if s.Track != nil {
			_, cleanup := removeWorktree(s.Track)
			err = errors.Join(err, cleanup)
		} else {
			err = errors.Join(err, os.Remove(dir))
		}
	}
	if removeErr := c.db.Remove(id); removeErr != nil {
		return errors.Join(err, removeErr)
	}
	a.Session = ""
	_ = os.Remove(file)
	return fmt.Errorf("%s: %w", dir, err)
}
