package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/packages/protocol"
)

type result struct {
	req protocol.Request
	protocol.Reply
	err error
}

func request(socket string, req protocol.Request) tea.Cmd {
	return func() tea.Msg { return exchange(socket, req) }
}

func exchange(socket string, req protocol.Request) result {
	req.Version = protocol.Version
	r := result{req: req}
	buf, err := json.Marshal(req)
	if err != nil {
		r.Error = err.Error()
		return r
	}
	if len(buf) > 64<<10 {
		r.Error = "Request exceeds Core's 64 KiB limit"
		return r
	}
	conn, err := net.DialTimeout("unix", socket, time.Second)
	if err != nil {
		r.err = err
		return r
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	if req.Op == "create_track" || req.Op == "end_track" || req.Op == "shutdown" || req.Op == "register_repository" ||
		req.Op == "inspect_git_plugin" || req.Op == "install_git_plugin" || req.Op == "update_git_plugin" || req.Op == "team_dispatch" {
		conn.SetDeadline(time.Now().Add(3 * time.Minute))
	}
	if _, r.err = conn.Write(append(buf, '\n')); r.err != nil {
		return r
	}
	if r.err = json.NewDecoder(conn).Decode(&r.Reply); r.err != nil {
		return r
	}
	switch {
	case r.Version != protocol.Version:
		r.err = fmt.Errorf("Core API %d incompatible with Terminal API %d", r.Version, protocol.Version)
	case req.Op == "hello":
		if r.Error != "" {
			r.err = errors.New(r.Error)
			return r
		}
		for _, op := range []string{"list", "attach", "input", "paste", "resize", "start", "stop"} {
			if !slices.Contains(r.Capabilities, op) {
				r.err = fmt.Errorf("Core lacks %s support", op)
				break
			}
		}
	case r.Error == "" && req.Op == "attach" && (r.Session == nil || r.Session.ID != req.ID || r.Terminal == nil):
		r.err = errors.New("incomplete attachment from Core")
	case r.Error == "" && (req.Op == "start" || req.Op == "create_track") && (r.Session == nil || r.Session.ID == ""):
		r.err = errors.New("missing session ID from Core")
	case r.Error == "" && strings.HasPrefix(req.Op, "team_") && !validTeam(req, r.Reply):
		r.err = errors.New("incomplete team from Core")
	case r.Error == "" && (req.Op == "start_workflow" || req.Op == "get_run") && (r.Run == nil || r.Run.ID == "" || req.ID != "" && req.ID != r.Run.ID):
		r.err = errors.New("missing workflow run from Core")
	}
	return r
}

// Only team_get may answer without a team: delegation isn't enabled.
func validTeam(req protocol.Request, r protocol.Reply) bool {
	if r.Team == nil {
		return req.Op == "team_get"
	}
	return r.Team.Main == req.ID
}

type tick time.Time

func clock() tea.Cmd {
	return tea.Tick(70*time.Millisecond, func(t time.Time) tea.Msg { return tick(t) })
}

// Only one call is ever in flight. Bubble Tea commands run concurrently;
// dispatching one per keystroke would reorder input and race snapshots.
func (m *model) next(now time.Time) tea.Cmd {
	if m.busy {
		return nil
	}
	var req protocol.Request
	switch {
	case !m.online:
		if now.Before(m.retry) {
			return nil
		}
		req.Op = "hello"
	case len(m.pending) > 0:
		req = m.pending[0]
		m.pending[0] = protocol.Request{}
		m.pending = m.pending[1:]
	case !now.Before(m.listAt):
		req.Op = "list"
	case m.active != "" && m.resize && m.writable() && !m.small():
		m.resize = false
		cols, rows := m.dimensions()
		if cols != m.screen.Cols || rows != m.screen.Rows {
			req = protocol.Request{Op: "resize", ID: m.active, Cols: cols, Rows: rows}
		}
	}
	if req.Op == "" && m.active != "" && m.platform == nil && !now.Before(m.frameAt) {
		req = protocol.Request{Op: "attach", ID: m.active}
		m.frameAt = now.Add(70 * time.Millisecond)
	}
	if req.Op == "" {
		return nil
	}
	m.busy = true
	return request(m.socket, req)
}

func (m *model) receive(r result, now time.Time) {
	m.busy = false
	if r.err != nil {
		// A lost reply doesn't say whether input, start or stop took effect.
		// Drop queued writes and renegotiate before trusting another screen.
		if len(m.pending) != 0 || m.changing || r.req.Op == "input" || r.req.Op == "paste" {
			m.notice = "Delivery uncertain. Check Grand Central before retrying."
		}
		m.pending, m.changing, m.form = nil, false, nil
		m.settings, m.menu, m.refreshing = nil, nil, false
		m.online, m.attached = false, false
		if m.platform != nil {
			m.platform.fresh, m.platform.refreshing = false, false
		}
		m.connection = r.err.Error()
		m.retry = now.Add(time.Second)
		return
	}
	switch r.req.Op {
	case "start", "stop", "create_track", "end_track", "start_workflow", "cancel_run", "forget_run", "decide_run",
		"team_enable", "team_answer", "team_cancel", "team_dispatch":
		m.changing = false
		m.listAt = time.Time{}
	case "inspect_plugin", "inspect_git_plugin":
		m.changing = false
		if r.Error == "" && m.settings != nil {
			if r.Plugin == nil || r.Plugin.Digest == "" {
				m.notice = "Core returned an incomplete plugin"
				return
			}
			var previous *protocol.Plugin
			if r.req.Op == "inspect_git_plugin" && r.req.PreviousDigest != "" {
				if m.settings.plugin == nil || m.settings.plugin.Digest != r.req.PreviousDigest {
					m.notice = "Plugin changed. Inspect it again."
					return
				}
				previous = m.settings.plugin
			}
			m.settings.gitPreview = r.req.Op == "inspect_git_plugin"
			m.settings.previous = previous
			m.settings.actions = r.Actions
			m.settings.editor = nil
			m.settings.plugin, m.settings.dir, m.settings.row = r.Plugin, r.req.Dir, 0
		}
	case "create_station", "rename_station", "remove_station", "register_repository", "unassign_repository", "forget_repository", "set_agent",
		"install_plugin", "enable_plugin", "disable_plugin", "remove_plugin", "install_git_plugin", "update_git_plugin",
		"grant_workflow", "revoke_workflow":
		m.listAt = time.Time{}
		m.changing = r.Error == "" && m.settings != nil
		if m.changing {
			m.refreshing = true
			m.settings.editor = nil
			m.settings.plugin = nil
			if r.req.Op == "create_station" {
				m.settings.stationID = r.StationID
			}
		}
	}
	if r.req.Op == "list" {
		m.listAt = now.Add(time.Second)
		if m.refreshing {
			m.refreshing, m.changing = false, false
			if r.Error != "" {
				m.settings = nil
			}
		}
	}
	if r.Error != "" {
		switch r.req.Op {
		case "create_track":
			m.notice = r.Error
			if r.Session != nil {
				m.form = nil
				m.open("")
			}
		case "attach":
			if r.req.ID == m.active {
				m.attached = false
				m.attachError = r.Error
				m.frameAt = now.Add(time.Second)
			}
		case "team_get":
			if p := m.platform; p != nil && p.main == r.req.ID {
				p.refreshing, p.fresh, p.problem = false, false, r.Error
			}
		case "input", "paste":
			m.notice = r.Error
			m.pending = slices.DeleteFunc(m.pending, func(q protocol.Request) bool {
				return q.ID == r.req.ID && (q.Op == "input" || q.Op == "paste")
			})
		default:
			m.notice = r.Error
		}
		return
	}
	switch r.req.Op {
	case "hello":
		m.online, m.connection = true, ""
		m.tracks = slices.Contains(r.Capabilities, "create_track") && slices.Contains(r.Capabilities, "end_track")
		m.plugins = supportsPlugins(r.Capabilities)
		m.workflows = supportsWorkflows(r.Capabilities)
		m.decisions = slices.Contains(r.Capabilities, "decide_run")
		m.teams = supportsTeams(r.Capabilities)
		if m.platform != nil {
			m.platform.fresh, m.platform.refreshing = false, false
			if m.teams {
				m.teamRefresh()
			} else {
				m.platform = nil
			}
		}
		if m.run != nil && m.workflows {
			m.pending = append(m.pending, protocol.Request{Op: "get_run", ID: m.run.ID})
		}
		m.gitPlugins = slices.Contains(r.Capabilities, "inspect_git_plugin") && slices.Contains(r.Capabilities, "install_git_plugin") && slices.Contains(r.Capabilities, "update_git_plugin")
		m.listAt, m.frameAt = time.Time{}, time.Time{}
		m.resize = true
		if len(m.launch) != 0 {
			m.start(m.launch)
			m.launch = nil
		}
	case "list":
		m.sessions, m.config = r.Sessions, r.Settings
		m.syncRuns(r.Runs)
		if _, ok := m.config.Station(m.stationID); !ok {
			m.stationID = ""
		}
		if m.config == nil {
			m.settings = nil
		} else if m.settings != nil && m.settings.launch != nil {
			st, ok := m.config.Station(m.settings.stationID)
			launch := m.settings.launch
			if !ok || !slices.ContainsFunc(st.Actions, func(a protocol.WorkflowAction) bool {
				return a.ID == launch.ID && a.Digest == launch.Digest && a.Grant == launch.Grant
			}) || st.Agent.Engine != launch.Engine {
				m.settings = nil
				m.notice = "Workflow access changed. Open Quick Access again."
			}
		} else if m.settings != nil {
			if _, ok := m.config.Station(m.settings.stationID); !ok {
				m.settings.stationID = protocol.DefaultStation
				m.settings.editor, m.menu = nil, nil
				m.settings.plugin, m.settings.row = nil, 0
			} else if p := m.settings.installedPlugin(); p != nil && !slices.Contains(m.config.Plugins, p.PluginRef) {
				m.settings.editor = nil
				m.settings.plugin, m.settings.row, m.menu = nil, 0, nil
				m.notice = "Plugin removed or replaced. Inspect it again."
			}
		}
		if m.active != "" && m.index(m.active) < 0 {
			m.open("")
			m.notice = "Session no longer listed"
		}
		m.move(0)
		m.syncPlatform()
	case "team_get", "team_enable", "team_answer", "team_cancel", "team_dispatch":
		m.teamReply(r)
	case "start_workflow":
		m.open("")
		m.run, m.selected = r.Run, r.Run.ID
	case "decide_run":
		m.runStep, m.scroll = "", 0
		m.pending = append(m.pending, protocol.Request{Op: "get_run", ID: r.req.ID})
	case "get_run":
		if m.run != nil && m.run.ID == r.req.ID {
			m.run = r.Run
		}
	case "forget_run":
		if m.run != nil && m.run.ID == r.req.ID {
			m.open("")
		}
	case "start", "create_track":
		m.form = nil
		m.sessions = append(m.sessions, *r.Session)
		m.open(r.Session.ID)
	case "stop", "end_track":
		if r.KeptBranch != "" {
			m.notice = "Kept branch " + r.KeptBranch
		}
		m.sessions = slices.DeleteFunc(m.sessions, func(s protocol.Session) bool { return s.ID == r.req.ID })
		if m.active == r.req.ID {
			m.open("")
		}
	case "attach":
		if r.req.ID != m.active {
			return
		}
		m.screen, m.attached, m.attachError = r.Terminal, true, ""
		if i := m.index(m.active); i >= 0 {
			m.sessions[i] = *r.Session
		}
		m.scroll = min(m.scroll, m.maxScroll())
		if r.Session.State != "running" {
			m.frameAt = now.Add(time.Second)
		}
	case "resize", "input", "paste":
		m.frameAt = time.Time{}
	}
}
