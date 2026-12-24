package core

import (
	"crypto/rand"
	"errors"
	"slices"
	"strings"
	"unicode"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

func (c *service) station(id string) (protocol.Station, error) {
	settings, err := c.db.Settings()
	if err != nil {
		return protocol.Station{}, err
	}
	st, ok := settings.Station(id)
	if !ok {
		return protocol.Station{}, errors.New("unknown Station")
	}
	return st, nil
}

func (c *service) configure(req protocol.Request) (protocol.Reply, error) {
	var reply protocol.Reply
	id := req.StationID
	switch req.Op {
	case "create_station", "rename_station":
		name := strings.TrimSpace(req.Name)
		if name == "" || len(name) > 80 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
			return reply, errors.New("use a single-line Station name of 1–80 bytes")
		}
		if req.Op == "create_station" {
			reply.StationID = rand.Text()[:idSize]
			return reply, c.db.CreateStation(reply.StationID, name)
		}
		if id == protocol.DefaultStation {
			return reply, errors.New("cannot rename the default Station")
		}
		return reply, c.db.RenameStation(id, name)
	case "remove_station":
		return reply, c.db.RemoveStation(id)
	case "set_agent":
		a := protocol.Agent{Engine: req.Engine, Model: req.Model}
		if id != "" && a == (protocol.Agent{}) {
			return reply, c.db.SetAgent(id, a)
		}
		if err := validateAgent(a); err != nil {
			return reply, err
		}
		return reply, c.db.SetAgent(id, a)
	case "register_repository", "unassign_repository":
		st, err := c.station(id)
		if err != nil {
			return reply, err
		}
		if req.Op == "unassign_repository" {
			return reply, c.db.UnassignRepository(st.ID, req.Repository)
		}
		root, _, err := repository(req.Dir)
		if err != nil {
			return reply, err
		}
		if strings.IndexFunc(root, unicode.IsControl) >= 0 {
			return reply, errors.New("repository path contains control characters")
		}
		return reply, c.db.RegisterRepository(st.ID, root)
	case "forget_repository":
		return reply, c.db.ForgetRepository(req.Repository)
	}
	return reply, errors.New("unknown settings operation")
}

func validateAgent(agent protocol.Agent) error {
	if agent.Engine != "claude" && agent.Engine != "cursor" {
		return errors.New("expected claude or cursor")
	}
	if len(agent.Model) > 128 || strings.HasPrefix(agent.Model, "-") ||
		strings.IndexFunc(agent.Model, unicode.IsSpace) >= 0 || strings.IndexFunc(agent.Model, unicode.IsControl) >= 0 {
		return errors.New("expected a model ID without spaces or flags")
	}
	return nil
}

func resolveTrack(st protocol.Station, req protocol.Request) (protocol.Agent, string, error) {
	a := st.Agent
	if req.Engine != "" && req.Engine != a.Engine {
		a = protocol.Agent{Engine: req.Engine}
	}
	if req.Model != "" {
		a.Model = req.Model
	}
	dir := req.Dir
	if req.Repository != "" {
		if dir != "" || !slices.Contains(st.Repositories, req.Repository) {
			return a, "", errors.New("select one repository assigned to this Station")
		}
		dir = req.Repository
	}
	return a, dir, validateAgent(a)
}
