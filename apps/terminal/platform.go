package main

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

const (
	tabParticipants = iota
	tabDecisions
	tabPlan
	tabActivity
	tabCount
)

// Core's documented delegation limits, quoted only in the consent text
// before delegation is enabled. An enabled team reports its own.
const (
	enableLive  = 3
	enableTotal = 8
)

// platform is the overlay for one Main Track's team. Every request about it
// carries the Main's session ID, whichever participant opened it.
type platform struct {
	main                      string
	team                      *protocol.Team
	loaded, fresh, refreshing bool
	problem                   string
	tab, row, scroll          int
	detail                    string // "", "assignment" or "decision"
	subject, unseen           string
	event                     int
}

func supportsTeams(ops []string) bool {
	for _, op := range []string{"team_get", "team_enable", "team_answer", "team_cancel", "team_dispatch"} {
		if !slices.Contains(ops, op) {
			return false
		}
	}
	return true
}

// platformMain is the Main whose team the active session belongs to: the
// session of an interactive Track, or the Main of a participant.
func (m *model) platformMain() (string, bool) {
	i := m.index(m.active)
	if i < 0 {
		return "", false
	}
	switch s := m.sessions[i]; {
	case s.Main != "":
		return s.Main, true
	case s.Track != nil:
		return s.ID, true
	}
	return "", false
}

func (m *model) platformAvailable() bool {
	_, ok := m.platformMain()
	return ok && m.teams && m.online
}

func (m *model) platformReady() bool {
	return m.platform != nil && m.online && m.platform.fresh && !m.changing
}

func (m *model) mainLabel() string {
	if p := m.platform; p != nil {
		if i := m.index(p.main); i >= 0 {
			return label(m.sessions[i])
		}
		return p.main
	}
	return ""
}

// pendingDecisions are the user-only decisions no answer event refers to.
func pendingDecisions(t *protocol.Team) []protocol.RelayEvent {
	if t == nil {
		return nil
	}
	var out []protocol.RelayEvent
	for _, e := range t.Messages {
		if e.Kind == "decision" && e.To == "user" && !slices.ContainsFunc(t.Messages, func(a protocol.RelayEvent) bool {
			return a.Kind == "answer" && a.ReplyTo == e.Number
		}) {
			out = append(out, e)
		}
	}
	return out
}

func cancellable(a protocol.Assignment) bool {
	return a.State == "queued" || a.State == "running" || a.State == "reported"
}

func (p *platform) assignment(id string) (protocol.Assignment, bool) {
	if p.team != nil {
		for _, a := range p.team.Assignments {
			if a.ID == id {
				return a, true
			}
		}
	}
	return protocol.Assignment{}, false
}

func (p *platform) pending(number int) (protocol.RelayEvent, bool) {
	for _, e := range pendingDecisions(p.team) {
		if e.Number == number {
			return e, true
		}
	}
	return protocol.RelayEvent{}, false
}

func (p *platform) queued() int {
	n := 0
	if p.team != nil {
		for _, a := range p.team.Assignments {
			if a.State == "queued" {
				n++
			}
		}
	}
	return n
}

func (p *platform) rows() int {
	switch {
	case p.team == nil || p.detail != "":
		return 0
	case p.tab == tabParticipants:
		return 1 + len(p.team.Assignments)
	case p.tab == tabDecisions:
		return len(pendingDecisions(p.team))
	}
	return 0
}

// current is the assignment a detail page shows or a list has selected.
func (p *platform) current() (protocol.Assignment, bool) {
	switch {
	case p.team == nil:
	case p.detail == "assignment":
		return p.assignment(p.subject)
	case p.detail == "" && p.tab == tabParticipants && p.row > 0 && p.row <= len(p.team.Assignments):
		return p.team.Assignments[p.row-1], true
	}
	return protocol.Assignment{}, false
}

func (p *platform) currentDecision() (protocol.RelayEvent, bool) {
	switch {
	case p.team == nil:
	case p.detail == "decision":
		return p.pending(p.event)
	case p.detail == "" && p.tab == tabDecisions:
		if d := pendingDecisions(p.team); p.row >= 0 && p.row < len(d) {
			return d[p.row], true
		}
	}
	return protocol.RelayEvent{}, false
}

// clamp keeps the view on something that still exists.
func (p *platform) clamp() string {
	note := ""
	switch p.detail {
	case "assignment":
		if _, ok := p.assignment(p.subject); !ok {
			p.detail, note = "", "Assignment no longer listed"
		}
	case "decision":
		if _, ok := p.pending(p.event); !ok {
			p.detail, note = "", "Decision already answered"
		}
	}
	p.row = max(0, min(p.row, p.rows()-1))
	return note
}

func (m *model) openPlatform() {
	main, ok := m.platformMain()
	switch {
	case !ok:
		m.notice = "Platform needs a Track or one of its participants"
	case !m.teams:
		m.notice = "Core lacks delegation support"
	case !m.online:
		m.notice = "Reconnecting…"
	default:
		m.menu, m.prefix = nil, false
		m.platform = &platform{main: main}
		m.pending = append(m.pending, protocol.Request{Op: "list"})
		m.teamRefresh()
	}
}

func (m *model) teamRefresh() {
	if p := m.platform; p != nil && m.online && !p.refreshing {
		p.refreshing = true
		m.pending = append(m.pending, protocol.Request{Op: "team_get", ID: p.main})
	}
}

func (m *model) teamSend(req protocol.Request) {
	m.notice, m.changing = "", true
	m.pending = append(m.pending, req)
}

// syncPlatform runs after every session list: it keeps an open Platform
// pointed at a live Main and asks for the team again.
func (m *model) syncPlatform() {
	if m.platform == nil {
		return
	}
	if m.index(m.platform.main) < 0 {
		m.platform, m.menu = nil, nil
		m.notice = "Main Track no longer listed"
		return
	}
	m.teamRefresh()
}

func (m *model) teamReply(r result) {
	p := m.platform
	if p == nil || p.main != r.req.ID {
		return
	}
	if r.req.Op == "team_get" {
		p.refreshing = false
	}
	p.team, p.loaded, p.fresh, p.problem = r.Team, true, true, ""
	switch r.req.Op {
	case "team_enable":
		m.notice = "Delegation enabled"
	case "team_answer":
		m.notice = "Answer sent"
	case "team_cancel":
		m.notice = "Assignment cancelled; its session keeps running"
	case "team_dispatch":
		m.notice = "Queued work dispatched"
	}
	if note := p.clamp(); note != "" && r.req.Op == "team_get" {
		m.notice = note
	}
	m.listForNewSessions(r.Team)
	if m.menu != nil && m.menu.outdated != nil && m.menu.outdated(p) {
		m.menu = nil
		m.notice = "Changed while open. Review it and try again."
	}
}

// listForNewSessions asks for a session list once for each new set of
// sessions a team names but the list lacks, so a retired participant whose
// ID stays in the ledger doesn't make the list poll without pause.
func (m *model) listForNewSessions(t *protocol.Team) {
	var unseen []string
	if t != nil {
		for _, a := range t.Assignments {
			if a.Session != "" && m.index(a.Session) < 0 {
				unseen = append(unseen, a.Session)
			}
		}
	}
	key := strings.Join(unseen, " ")
	if key != "" && key != m.platform.unseen {
		m.listAt = time.Time{}
	}
	m.platform.unseen = key
}

func (m *model) teamMove(delta int) {
	p := m.platform
	if p.detail == "" && (p.tab == tabParticipants || p.tab == tabDecisions) {
		p.row = max(0, min(p.rows()-1, p.row+delta))
		return
	}
	p.scroll = max(0, min(max(0, len(m.teamLines())-m.teamRows()), p.scroll+delta))
}

func (m *model) teamEnter() {
	p := m.platform
	switch {
	case p.team == nil:
	case p.detail == "assignment":
		if a, ok := p.current(); ok {
			m.teamOpen(m.participant(a))
		}
	case p.detail == "decision":
		m.confirmAnswer()
	case p.tab == tabParticipants && p.row == 0:
		m.teamOpen(p.main)
	case p.tab == tabParticipants:
		if a, ok := p.current(); ok {
			p.detail, p.subject, p.scroll = "assignment", a.ID, 0
		}
	case p.tab == tabDecisions:
		if d, ok := p.currentDecision(); ok {
			p.detail, p.event, p.scroll = "decision", d.Number, 0
		}
	}
}

// participant is the live session running an assignment, if any.
func (m *model) participant(a protocol.Assignment) string {
	p := m.platform
	i := slices.IndexFunc(m.sessions, func(s protocol.Session) bool {
		return s.Main == p.main && (s.ID == a.Session || a.Session == "" && s.Assignment == a.ID)
	})
	if i < 0 {
		return ""
	}
	return m.sessions[i].ID
}

func (m *model) openTarget() string {
	p := m.platform
	if p.detail == "" && p.tab == tabParticipants && p.row == 0 {
		return p.main
	}
	if a, ok := p.current(); ok {
		return m.participant(a)
	}
	return ""
}

func (m *model) teamOpen(id string) {
	p := m.platform
	i := m.index(id)
	if id == "" || i < 0 || id != p.main && m.sessions[i].Main != p.main {
		m.notice = "No live session to open"
		m.listAt = time.Time{}
		return
	}
	m.platform = nil
	if id != m.active {
		m.open(id)
	}
}

func (m *model) platformAct(a action) {
	if a.name == "platform" {
		m.openPlatform()
		return
	}
	p := m.platform
	if p == nil {
		return
	}
	n, _ := strconv.Atoi(a.id)
	switch a.name {
	case "team-back":
		if p.detail != "" {
			p.detail, p.scroll = "", 0
		} else {
			m.platform = nil
		}
	case "team-tab":
		if p.team != nil && n >= 0 && n < tabCount {
			p.tab, p.row, p.scroll, p.detail = n, 0, 0, ""
		}
	case "team-row":
		if p.detail == "" && n >= 0 && n < p.rows() {
			p.row = n
			m.teamEnter()
		}
	case "team-enter":
		m.teamEnter()
	case "team-open":
		m.teamOpen(a.id)
	case "team-end":
		if m.platformReady() {
			m.confirmEnd(a.id)
		} else {
			m.notice = "Waiting for Core's current team"
		}
	case "team-enable":
		m.confirmEnable()
	case "team-dispatch":
		m.confirmDispatch()
	case "team-cancel":
		m.confirmCancel(a.id)
	case "team-answer":
		m.confirmAnswer()
	case "team-enable-confirmed":
		if m.platformReady() && p.team == nil && a.id == p.main {
			m.teamSend(protocol.Request{Op: "team_enable", ID: p.main})
		}
	case "team-dispatch-confirmed":
		if m.platformReady() && p.queued() > 0 {
			m.teamSend(protocol.Request{Op: "team_dispatch", ID: p.main})
		}
	case "team-cancel-confirmed":
		asg, ok := p.assignment(a.id)
		if !m.platformReady() || !ok || !cancellable(asg) {
			m.notice = "Assignment changed. Review it again."
			return
		}
		m.teamSend(protocol.Request{Op: "team_cancel", ID: p.main, Team: &protocol.TeamCommand{Assignment: asg.ID}})
	case "team-answered":
		num, text, _ := strings.Cut(a.id, "\x00")
		number, _ := strconv.Atoi(num)
		ev, ok := p.pending(number)
		if !m.platformReady() || !ok || !slices.Contains(ev.Options, text) {
			m.notice = "Decision changed. Review it again."
			return
		}
		m.teamSend(protocol.Request{Op: "team_answer", ID: p.main, Team: &protocol.TeamCommand{ReplyTo: number, Text: text}})
	}
}
