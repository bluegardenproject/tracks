package core

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"

	"github.com/bluegardenproject/tracks/apps/core/internal/store"
	"github.com/bluegardenproject/tracks/apps/core/internal/supervisor"
	"github.com/bluegardenproject/tracks/packages/protocol"
)

const idSize = 20

type service struct {
	dir string
	db  *store.Registry

	pluginsMu sync.Mutex
	running   map[string]activeRun
	workers   sync.WaitGroup
	mu        sync.Mutex
	sessions  map[string]*session
}

type session struct {
	mu     sync.Mutex
	teamMu sync.Mutex
	protocol.Session
}

func recoverSessions(dir string, db *store.Registry) (*service, error) {
	if err := db.InterruptRuns(); err != nil {
		return nil, err
	}
	records, err := db.Load()
	if err != nil {
		return nil, err
	}
	c := &service{dir: dir, db: db, sessions: make(map[string]*session)}
	for _, record := range records {
		if len(record.ID) != idSize || filepath.Base(record.ID) != record.ID {
			return nil, errors.New("invalid session ID in registry")
		}
		if record.ExitCode != nil {
			record.State = "exited"
		}
		c.sessions[record.ID] = &session{Session: record}
	}
	_, err = c.list()
	return c, err
}

func (c *service) start(req protocol.Request) (protocol.Reply, error) {
	if len(req.Argv) == 0 || req.Argv[0] == "" {
		return protocol.Reply{}, errors.New("start requires argv")
	}
	if req.Dir != "" && !filepath.IsAbs(req.Dir) {
		return protocol.Reply{}, errors.New("dir must be absolute")
	}
	st, err := c.station(req.StationID)
	if err != nil {
		return protocol.Reply{}, err
	}
	return c.launch(req.Argv, req.Dir, st.ID, nil)
}

func (c *service) launch(argv []string, dir, stationID string, track *protocol.Track) (protocol.Reply, error) {
	id := rand.Text()[:idSize]
	// Commit the identity before launching. Recovery probes that identity;
	// it never needs the original command and cannot run it twice.
	record := protocol.Session{ID: id, StationID: stationID, State: "running", Track: track}
	var key string
	if track != nil {
		key = rand.Text()
	}
	if err := c.db.AddParticipant(record, key, nil); err != nil {
		return protocol.Reply{}, err
	}
	var env []string
	if track != nil {
		var err error
		env, err = c.participantEnv(dir, stationID, id, key)
		if err != nil {
			return protocol.Reply{}, errors.Join(err, c.db.Remove(id))
		}
		if err := checkout(track); err != nil {
			return protocol.Reply{}, errors.Join(err, c.db.Remove(id))
		}
	}
	keep, err := supervisor.Launch(filepath.Join(c.dir, id), argv, dir, env)
	if !keep {
		if track != nil {
			if _, cleanup := removeWorktree(track); cleanup != nil {
				err = errors.Join(err, fmt.Errorf("check %s: %w", dir, cleanup))
			}
		}
		return protocol.Reply{}, errors.Join(err, c.db.Remove(id))
	}
	if err != nil {
		record.State = "unavailable"
	}
	c.mu.Lock()
	c.sessions[id] = &session{Session: record}
	c.mu.Unlock()
	return protocol.Reply{Session: &record}, err
}

func (c *service) list() (protocol.Reply, error) {
	c.mu.Lock()
	sessions := make([]*session, 0, len(c.sessions))
	for _, s := range c.sessions {
		sessions = append(sessions, s)
	}
	c.mu.Unlock()
	records := make([]protocol.Session, len(sessions))
	errs := make([]error, len(sessions))
	var wg sync.WaitGroup
	for i, s := range sessions {
		wg.Go(func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.State != "stopped" && s.ExitCode == nil {
				_, code, err := supervisor.Call(filepath.Join(c.dir, s.ID), "status", protocol.Request{})
				errs[i] = c.observe(s, code, err)
			}
			records[i] = s.Session
		})
	}
	wg.Wait()
	records = slices.DeleteFunc(records, func(s protocol.Session) bool { return s.State == "stopped" })
	slices.SortFunc(records, func(a, b protocol.Session) int { return strings.Compare(a.ID, b.ID) })
	counts, err := c.db.DecisionCounts()
	if err != nil {
		return protocol.Reply{}, err
	}
	for i := range records {
		records[i].Decisions = counts[records[i].ID]
	}
	settings, err := c.db.Settings()
	runs, runErr := c.db.Runs()
	return protocol.Reply{Sessions: records, Settings: settings, Runs: runs}, errors.Join(err, runErr, errors.Join(errs...))
}

func gone(err error) bool {
	return errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED)
}

func (c *service) observe(s *session, code *int, err error) error {
	switch {
	case s.ExitCode != nil:
		s.State = "exited"
	case code != nil:
		if err := c.db.Exited(s.ID, *code); err != nil {
			return err
		}
		s.State, s.ExitCode = "exited", code
	case gone(err):
		s.State = "interrupted"
	case err != nil:
		s.State = "unavailable"
	default:
		s.State = "running"
	}
	return nil
}

func (c *service) lookup(id string) *session {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sessions[id]
}

func (c *service) visit(req protocol.Request) (protocol.Reply, error) {
	s := c.lookup(req.ID)
	if s == nil {
		return protocol.Reply{}, fmt.Errorf("unknown session %q", req.ID)
	}
	if req.Op == "end_track" {
		return c.endParticipant(s)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.State == "stopped" {
		return protocol.Reply{}, errors.New("session stopped")
	}
	op := req.Op
	if op == "attach" {
		op = "snapshot"
	}
	path := filepath.Join(c.dir, s.ID)
	if op == "stop" && (s.Track != nil || s.Main != "") {
		return protocol.Reply{}, errors.New("use end_track for a Track")
	}
	terminal, code, err := supervisor.Call(path, op, req)
	var reply protocol.Reply
	switch op {
	case "stop":
		if err != nil && !(gone(err) && s.ExitCode != nil) {
			return reply, fmt.Errorf("stop not confirmed: %w", err)
		}
		if code == nil && s.ExitCode == nil {
			return reply, errors.New("stop not confirmed: missing exit status")
		}
		return reply, c.forget(s)
	case "snapshot":
		if updateErr := c.observe(s, code, err); updateErr != nil {
			return reply, updateErr
		}
		record := s.Session
		reply.Session = &record
		if terminal.Cols != 0 {
			reply.Terminal = &terminal
		}
	}
	return reply, err
}

func (c *service) forget(s *session) error {
	if err := c.db.Remove(s.ID); err != nil {
		return err
	}
	c.mu.Lock()
	delete(c.sessions, s.ID)
	c.mu.Unlock()
	s.State = "stopped"
	return nil
}
