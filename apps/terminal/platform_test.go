package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/bluegardenproject/tracks/packages/protocol"
	"github.com/charmbracelet/x/ansi"
)

var teamOps = []string{"team_get", "team_enable", "team_answer", "team_cancel", "team_dispatch"}

func teamModel() *model {
	track := func(name string) *protocol.Track {
		return &protocol.Track{ID: name, Name: name, Engine: "claude", Model: "opus", Dir: "/work/" + name}
	}
	sessions := []protocol.Session{
		{ID: "MAIN", State: "running", Track: track("Brain"), Decisions: 2},
		{ID: "CHILD", State: "running", Main: "MAIN", Assignment: "ui", Track: track("ui side")},
		{ID: "TRAIN", State: "running", Main: "MAIN", Assignment: "rev"},
	}
	return &model{width: 128, height: 38, online: true, attached: true, teams: true,
		sessions: sessions, active: "MAIN", selected: "MAIN",
		screen: &protocol.Terminal{Cols: 92, Rows: 32, Screen: "conversation"}}
}

func sampleTeam() *protocol.Team {
	return &protocol.Team{Main: "MAIN", Version: 2, Limit: 3, Budget: 8,
		Assignments: []protocol.Assignment{
			{Brief: protocol.Brief{ID: "ui", Role: "side", Objective: "Build the CSV UI", Criteria: "Tests pass", Needs: []string{"api"}},
				State: "running", Session: "CHILD", Agent: protocol.Agent{Engine: "claude", Model: "opus"}, Branch: "feat/ui", Revision: "abc123", Evidence: "Unit tests green"},
			{Brief: protocol.Brief{ID: "api", Role: "side", Objective: "Expose the export API", Criteria: "Contract test"}, State: "queued", Agent: protocol.Agent{Engine: "claude"}},
			{Brief: protocol.Brief{ID: "rev", Role: "train", Objective: "Review the UI", Criteria: "No blocking findings"},
				State: "reported", Session: "TRAIN", Problem: "Flaky check"},
			{Brief: protocol.Brief{ID: "old", Role: "side", Objective: "Spike"}, State: "done"},
		},
		History: []protocol.PlanChange{
			{Version: 1, Reason: "Initial split", Briefs: []protocol.Brief{{ID: "ui", Role: "side", Objective: "Build the CSV UI"}}},
			{Version: 2, Reason: "Add a reviewer", Briefs: []protocol.Brief{{ID: "rev", Role: "train", Objective: "Review the UI", Needs: []string{"ui"}}}},
		},
		Messages: []protocol.RelayEvent{
			{Number: 1, From: "ui", To: "MAIN", Kind: "question", Text: "Which format?"},
			{Number: 2, From: "ui", To: "user", Kind: "decision", Text: "Include pending transactions?", Options: []string{"Yes", "No"}},
			{Number: 3, From: "rev", To: "user", Kind: "decision", Text: "Merge now?", Options: []string{"Merge", "Wait"}},
			{Number: 4, From: "user", To: "rev", Kind: "answer", Text: "Wait", ReplyTo: 3},
			{Number: 5, From: "api", To: "user", Kind: "decision", Text: "Free text needed"},
		}}
}

func view(m *model) string { return ansi.Strip(m.View().Content) }

func teamKeys(m *model, keys ...string) {
	for _, k := range keys {
		msg := tea.KeyPressMsg{Code: []rune(k)[0], Text: k}
		switch k {
		case "ctrl+b":
			msg = tea.KeyPressMsg{Code: 'b', Mod: tea.ModCtrl}
		case "enter":
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "esc":
			msg = tea.KeyPressMsg{Code: tea.KeyEsc}
		case "down":
			msg = tea.KeyPressMsg{Code: tea.KeyDown}
		case "up":
			msg = tea.KeyPressMsg{Code: tea.KeyUp}
		case "right":
			msg = tea.KeyPressMsg{Code: tea.KeyRight}
		case "tab":
			msg = tea.KeyPressMsg{Code: tea.KeyTab}
		}
		m.Update(msg)
	}
}

func clickText(t *testing.T, m *model, text string) {
	t.Helper()
	for y, line := range strings.Split(view(m), "\n") {
		if before, _, ok := strings.Cut(line, text); ok {
			m.mouse(tea.MouseClickMsg{Button: tea.MouseLeft, X: lipgloss.Width(before), Y: y})
			return
		}
	}
	t.Fatalf("missing %q in\n%s", text, view(m))
}

func reply(m *model, req protocol.Request, team *protocol.Team) {
	m.receive(result{req: req, Reply: protocol.Reply{Version: protocol.Version, Team: team}}, time.Now())
}

// openTeam opens Platform and answers its first team_get.
func openTeam(t *testing.T, m *model, team *protocol.Team) {
	t.Helper()
	teamKeys(m, "ctrl+b", "p")
	if m.platform == nil {
		t.Fatalf("not open: %+v", m.pending)
	}
	req := only(t, m, "team_get")
	reply(m, req, team)
}

func only(t *testing.T, m *model, op string) protocol.Request {
	t.Helper()
	var calls []protocol.Request
	for _, r := range m.pending {
		if r.Op != "list" {
			calls = append(calls, r)
		}
	}
	if len(calls) != 1 || calls[0].Op != op {
		t.Fatalf("want one %s, got %+v", op, m.pending)
	}
	m.pending = nil
	return calls[0]
}

func TestPlatformOpensOnTracksAndParticipants(t *testing.T) {
	m := teamModel()
	if !strings.Contains(view(m), "Platform") {
		t.Fatal("no Platform button on a Track")
	}
	teamKeys(m, "ctrl+b", "p")
	if req := only(t, m, "team_get"); req.ID != "MAIN" || req.Team != nil {
		t.Fatalf("request: %+v", req)
	}
	for _, id := range []string{"CHILD", "TRAIN"} {
		m.platform = nil
		m.open(id)
		m.platformAct(action{name: "platform"})
		if req := only(t, m, "team_get"); req.ID != "MAIN" {
			t.Fatalf("%s asked for %q, not its Main", id, req.ID)
		}
		if !strings.Contains(view(m), "Platform · Brain · from ") {
			t.Fatal(view(m))
		}
	}
	m.platform = nil
	m.sessions = append(m.sessions, protocol.Session{ID: "SH", State: "running"})
	m.open("SH")
	teamKeys(m, "ctrl+b", "p")
	for _, h := range m.draw().hits {
		if h.name == "platform" {
			t.Fatal("Platform button on a plain shell")
		}
	}
	if m.platform != nil || len(m.pending) != 0 {
		t.Fatal("Platform for a plain shell")
	}
	m.open("MAIN")
	m.teams = false
	teamKeys(m, "ctrl+b", "p")
	if m.platform != nil || len(m.pending) != 0 || !strings.Contains(m.notice, "delegation") {
		t.Fatalf("offered Platform without capability: %q", m.notice)
	}
	for _, h := range m.draw().hits {
		if h.name == "platform" {
			t.Fatal("Platform button without capability")
		}
	}
	m.receive(result{req: protocol.Request{Op: "hello"}, Reply: protocol.Reply{Capabilities: teamOps}}, time.Now())
	if !m.teams {
		t.Fatal("hello did not enable delegation")
	}
}

func TestChildrenHiddenAndDecisionCounts(t *testing.T) {
	m := teamModel()
	m.config = &protocol.Settings{}
	for _, active := range []string{"MAIN", "CHILD", ""} {
		m.open(active)
		raw := view(m)
		list := raw
		if active != "" {
			var side []string
			for _, line := range strings.Split(raw, "\n")[:m.height-4] {
				side = append(side, ansi.Cut(line, 0, m.side()))
			}
			list = strings.Join(side, "\n")
		}
		if strings.Contains(list, "ui side") || strings.Contains(list, "TRAIN") || strings.Contains(list, "CHILD ·") {
			t.Fatalf("participant listed with %q active:\n%s", active, raw)
		}
		if !strings.Contains(raw, "Brain") {
			t.Fatal(raw)
		}
		if active == "" && !strings.Contains(raw, "2 decisions") || active != "" && !strings.Contains(raw, "! 2") {
			t.Fatalf("missing decision count with %q active:\n%s", active, raw)
		}
	}
	m.open("CHILD")
	if m.root(m.active) != "MAIN" {
		t.Fatal("participant has no root")
	}
	m.sessions = append([]protocol.Session{{ID: "FIRST", State: "running"}}, m.sessions...)
	m.move(0)
	if m.selected != "MAIN" {
		t.Fatalf("list refresh moved the selection from a participant's Main to %q", m.selected)
	}
	m.open("CHILD")
	m.move(1)
	if m.selected != "MAIN" {
		t.Fatalf("no neighbour after the Main: %q", m.selected)
	}
	m.open("CHILD")
	m.move(-1)
	if m.selected != "FIRST" {
		t.Fatalf("neighbour before the Main: %q", m.selected)
	}
	m.sessions = m.sessions[1:]
	m.open("CHILD")
	teamKeys(m, "ctrl+b", "down")
	if m.active != "MAIN" {
		t.Fatalf("sidebar move from a participant landed on %q", m.active)
	}
}

func TestEnableNeedsExplicitConfirmationPerMain(t *testing.T) {
	m := teamModel()
	openTeam(t, m, nil)
	raw := view(m)
	for _, want := range []string{"not enabled for Brain", "up to 3 live and 8 in total", "claude · opus", "incur charges", "Nothing is enabled automatically"} {
		if !strings.Contains(raw, want) {
			t.Fatalf("missing %q:\n%s", want, raw)
		}
	}
	teamKeys(m, "d", "c", "a", "enter")
	if len(m.pending) != 0 || m.menu != nil {
		t.Fatal("acted on an unrelated key")
	}
	teamKeys(m, "e")
	if m.menu == nil || m.menu.Items[m.menu.Cursor].Label != "Back" {
		t.Fatal("Back is not the default")
	}
	teamKeys(m, "enter")
	if m.menu != nil || len(m.pending) != 0 {
		t.Fatal("Enter on the default enabled delegation")
	}
	clickText(t, m, "Enable delegation…")
	teamKeys(m, "esc")
	if m.menu != nil || len(m.pending) != 0 || m.platform == nil {
		t.Fatal("Esc did not dismiss only the confirmation")
	}
	teamKeys(m, "e", "down", "enter")
	req := only(t, m, "team_enable")
	if req.ID != "MAIN" || req.Team != nil || !m.changing {
		t.Fatalf("enable: %+v", req)
	}
	teamKeys(m, "e")
	if m.menu != nil {
		t.Fatal("second confirmation while one call is in flight")
	}
	reply(m, req, sampleTeam())
	if m.changing || m.platform.team == nil || !strings.Contains(view(m), "Participants 4") {
		t.Fatal(view(m))
	}
	m.platform.team = nil
	m.act(action{name: "team-enable-confirmed", id: "OTHER"})
	if len(m.pending) != 0 {
		t.Fatal("enabled for a Main the user did not confirm")
	}
}

func TestParticipantsAndAssignmentDetail(t *testing.T) {
	m := teamModel()
	openTeam(t, m, sampleTeam())
	raw := view(m)
	for _, want := range []string{"Participants 4", "Decisions 2", "Plan v2", "Activity 5", "3 live max · budget 8 · plan v2", "2 decisions waiting",
		"Main · Brain", "ui", "running", "needs api", "api", "queued", "rev", "train", "reported", "! Flaky check", "old", "done"} {
		if !strings.Contains(raw, want) {
			t.Fatalf("missing %q:\n%s", want, raw)
		}
	}
	clickText(t, m, "needs api")
	detail := view(m)
	for _, want := range []string{"Participants › ui", "side", "running", "claude · opus", "CHILD", "api", "feat/ui", "abc123",
		"Build the CSV UI", "Tests pass", "Unit tests green"} {
		if !strings.Contains(detail, want) {
			t.Fatalf("missing %q:\n%s", want, detail)
		}
	}
	reply(m, protocol.Request{Op: "team_get", ID: m.platform.main}, sampleTeam())
	teamKeys(m, "esc")
	teamKeys(m, "down", "down", "enter")
	if detail := view(m); !strings.Contains(detail, "Problem") || !strings.Contains(detail, "Flaky check") || !strings.Contains(detail, "TRAIN") {
		t.Fatal(detail)
	}
	teamKeys(m, "esc", "esc")
	if m.platform != nil {
		t.Fatal("Esc did not leave Platform")
	}
}

func TestPlanAndActivity(t *testing.T) {
	m := teamModel()
	openTeam(t, m, sampleTeam())
	teamKeys(m, "3")
	raw := view(m)
	if strings.Index(raw, "Plan v2 · current") > strings.Index(raw, "Plan v1") || !strings.Contains(raw, "Add a reviewer") || !strings.Contains(raw, "after ui") {
		t.Fatal(raw)
	}
	clickText(t, m, "Activity 5")
	raw = view(m)
	for _, want := range []string{"#5 api → user · decision · waiting for you", "#4 user → rev · answer · reply to #3", "Options: Merge | Wait", "Which format?"} {
		if !strings.Contains(raw, want) {
			t.Fatalf("missing %q:\n%s", want, raw)
		}
	}
	if strings.Contains(raw, "#3 rev → user · decision · waiting") {
		t.Fatal("answered decision shown as pending")
	}
	m.height = 14
	before := view(m)
	teamKeys(m, "down", "down", "down")
	if view(m) == before || m.platform.scroll != 3 {
		t.Fatal("activity did not scroll")
	}
	m.mouse(tea.MouseWheelMsg{Button: tea.MouseWheelUp, X: 5, Y: 5})
	if m.platform.scroll != 0 {
		t.Fatalf("wheel scroll %d", m.platform.scroll)
	}
}

func TestAnswerDecision(t *testing.T) {
	m := teamModel()
	openTeam(t, m, sampleTeam())
	clickText(t, m, "Decisions 2")
	raw := view(m)
	if !strings.Contains(raw, "Include pending transactions?") || strings.Contains(raw, "Merge now?") {
		t.Fatalf("pending list:\n%s", raw)
	}
	teamKeys(m, "enter")
	detail := view(m)
	for _, want := range []string{"Decisions › #2", "Question", "Include pending transactions?", "1. Yes", "2. No", "Asked by", "Build the CSV UI", "Tests pass", "Which format?"} {
		if !strings.Contains(detail, want) {
			t.Fatalf("missing %q:\n%s", want, detail)
		}
	}
	teamKeys(m, "a")
	if m.menu == nil || m.menu.Cursor != 0 || m.menu.Items[0].Label != "Back" || len(m.menu.Items) != 3 {
		t.Fatalf("menu: %+v", m.menu)
	}
	teamKeys(m, "enter")
	if len(m.pending) != 0 || m.menu != nil || m.platform.detail != "decision" {
		t.Fatal("Back answered or left the decision")
	}
	teamKeys(m, "a", "down", "enter")
	req := only(t, m, "team_answer")
	if req.ID != "MAIN" || req.Team == nil || req.Team.ReplyTo != 2 || req.Team.Text != "Yes" || req.Team.Kind != "" || req.Team.To != "" {
		t.Fatalf("answer: %+v %+v", req, req.Team)
	}
	team := sampleTeam()
	team.Messages = append(team.Messages, protocol.RelayEvent{Number: 6, From: "user", To: "ui", Kind: "answer", Text: "Yes", ReplyTo: 2})
	reply(m, req, team)
	if m.platform.detail != "" || len(pendingDecisions(m.platform.team)) != 1 || !strings.Contains(m.notice, "Answer sent") {
		t.Fatal("answered decision still pending")
	}
	teamKeys(m, "enter", "a")
	if m.menu != nil || !strings.Contains(m.notice, "No choices") {
		t.Fatalf("answered without choices: %q", m.notice)
	}
}

func TestStaleDecisionAndAssignmentActions(t *testing.T) {
	m := teamModel()
	openTeam(t, m, sampleTeam())
	teamKeys(m, "2", "enter", "a")
	if m.menu == nil {
		t.Fatal("no menu")
	}
	answered := sampleTeam()
	answered.Messages = append(answered.Messages, protocol.RelayEvent{Number: 6, From: "user", To: "ui", Kind: "answer", Text: "No", ReplyTo: 2})
	reply(m, protocol.Request{Op: "team_get", ID: "MAIN"}, answered)
	if m.menu != nil || m.platform.detail != "" || !strings.Contains(m.notice, "answered") && !strings.Contains(m.notice, "Changed") {
		t.Fatalf("menu survived an answer: %q", m.notice)
	}
	m.act(action{name: "team-answered", id: "2\x00Yes"})
	m.act(action{name: "team-answered", id: "5\x00Anything"})
	m.act(action{name: "team-cancel-confirmed", id: "old"})
	m.act(action{name: "team-cancel-confirmed", id: "gone"})
	m.act(action{name: "team-dispatch-confirmed"})
	if len(m.pending) != 1 || m.pending[0].Op != "team_dispatch" {
		t.Fatalf("stale actions queued: %+v", m.pending)
	}
	m.pending = nil
	reply(m, protocol.Request{Op: "team_get", ID: "OTHER"}, nil)
	reply(m, protocol.Request{Op: "team_get", ID: "MAIN"}, &protocol.Team{Main: "MAIN"})
	m.act(action{name: "team-dispatch-confirmed"})
	if len(m.pending) != 0 {
		t.Fatal("dispatched with nothing queued")
	}
}

func TestCancelAssignmentDoesNotStopItsSession(t *testing.T) {
	m := teamModel()
	openTeam(t, m, sampleTeam())
	teamKeys(m, "down", "enter", "c")
	if m.menu == nil || !strings.Contains(m.menu.Items[1].Detail, "Does not stop its session") || m.menu.Items[0].Label != "Back" {
		t.Fatalf("confirmation: %+v", m.menu)
	}
	teamKeys(m, "enter")
	if len(m.pending) != 0 {
		t.Fatal("Back cancelled")
	}
	teamKeys(m, "c", "down", "enter")
	req := only(t, m, "team_cancel")
	if req.ID != "MAIN" || req.Team == nil || req.Team.Assignment != "ui" {
		t.Fatalf("cancel: %+v %+v", req, req.Team)
	}
	m.changing = false
	for _, id := range []string{"old", "gone"} {
		m.act(action{name: "team-cancel", id: id})
		if m.menu != nil || !strings.Contains(m.notice, "Only queued") {
			t.Fatalf("offered cancel for %s", id)
		}
	}
	m.platform.detail = ""
	m.platform.row = 4
	teamKeys(m, "c")
	if m.menu != nil {
		t.Fatal("cancel offered for a finished assignment")
	}
	if got := view(m); strings.Contains(got, "Cancel assignment…") {
		t.Fatalf("button for a finished assignment:\n%s", got)
	}
}

func TestDispatchNeedsConfirmation(t *testing.T) {
	m := teamModel()
	openTeam(t, m, sampleTeam())
	if !strings.Contains(view(m), "Dispatch 1 queued…") {
		t.Fatal(view(m))
	}
	teamKeys(m, "d")
	if m.menu == nil || m.menu.Items[0].Label != "Back" || !strings.Contains(m.menu.Items[1].Detail, "incur charges") {
		t.Fatalf("confirmation: %+v", m.menu)
	}
	teamKeys(m, "enter")
	if len(m.pending) != 0 {
		t.Fatal("Back dispatched")
	}
	clickText(t, m, "Dispatch 1 queued…")
	teamKeys(m, "down", "enter")
	if req := only(t, m, "team_dispatch"); req.ID != "MAIN" {
		t.Fatalf("dispatch: %+v", req)
	}
}

func TestSwitchBetweenMainAndParticipants(t *testing.T) {
	m := teamModel()
	openTeam(t, m, sampleTeam())
	teamKeys(m, "down", "enter", "enter")
	if m.active != "CHILD" || m.platform != nil {
		t.Fatalf("active %q", m.active)
	}
	if !strings.Contains(view(m), "End Track…") {
		t.Fatal("participant with a Track is not endable")
	}
	openTeam(t, m, sampleTeam())
	if !strings.Contains(view(m), "from ui side") {
		t.Fatal(view(m))
	}
	teamKeys(m, "enter")
	if m.active != "MAIN" || m.platform != nil || m.attached {
		t.Fatalf("did not return to Main: %q", m.active)
	}
	m.attached = true
	openTeam(t, m, sampleTeam())
	teamKeys(m, "down", "down", "down", "o")
	if m.active != "TRAIN" {
		t.Fatalf("train without a Track not opened: %q", m.active)
	}
	if got := view(m); !strings.Contains(got, "End Participant…") || !strings.Contains(got, "Platform") {
		t.Fatal(got)
	}
	openTeam(t, m, sampleTeam())
	teamKeys(m, "down", "down", "down", "down", "o")
	if m.platform == nil || m.active != "TRAIN" || !strings.Contains(m.notice, "No live session") {
		t.Fatal("opened a finished assignment")
	}
	m.sessions = m.sessions[:2]
	m.platform.row = 3
	teamKeys(m, "o")
	if m.active != "TRAIN" || m.platform == nil {
		t.Fatal("opened an ended participant")
	}
}

func TestPlatformBlocksInputLeakage(t *testing.T) {
	m := teamModel()
	openTeam(t, m, sampleTeam())
	for _, k := range []string{"h", "i", "ctrl+b", "q", "esc", "enter", "tab"} {
		if k == "esc" {
			continue
		}
		teamKeys(m, k)
	}
	m.Update(tea.PasteMsg{Content: "secret"})
	m.mouse(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: 50, Y: 10})
	m.send("input", "direct")
	m.send("paste", "direct")
	for _, r := range m.pending {
		if r.Op == "input" || r.Op == "paste" {
			t.Fatalf("leaked into the session: %+v", r)
		}
	}
	if m.writable() || m.View().Cursor != nil {
		t.Fatal("session still writable under Platform")
	}
	m.busy, m.pending = false, nil
	teamKeys(m, "esc")
	if m.platform != nil || !m.writable() {
		t.Fatal("closing Platform did not return the session")
	}
	teamKeys(m, "esc")
	if len(m.pending) != 1 || m.pending[0].Text != "\x1b" {
		t.Fatalf("Esc after closing should reach the session: %+v", m.pending)
	}
}

func TestPlatformPausesAttachPolling(t *testing.T) {
	m := teamModel()
	openTeam(t, m, sampleTeam())
	m.listAt = time.Now().Add(time.Hour)
	m.frameAt = time.Time{}
	if m.next(time.Now()) != nil {
		t.Fatal("attached while Platform covers the session")
	}
	m.platform = nil
	if m.next(time.Now()) == nil {
		t.Fatal("no attach after Platform closed")
	}
}

func TestLostReplyNeverReplaysTeamWrites(t *testing.T) {
	m := teamModel()
	openTeam(t, m, sampleTeam())
	teamKeys(m, "2", "enter", "a", "down", "enter")
	req := only(t, m, "team_answer")
	m.busy = true
	m.pending = append(m.pending, protocol.Request{Op: "team_dispatch", ID: "MAIN"})
	m.receive(result{req: req, err: errors.New("offline")}, time.Now())
	if len(m.pending) != 0 || m.changing || m.online || m.platform.fresh || !strings.Contains(m.notice, "uncertain") {
		t.Fatalf("after loss: pending %+v changing %v notice %q", m.pending, m.changing, m.notice)
	}
	if !strings.Contains(view(m), "Reconnecting") {
		t.Fatal(view(m))
	}
	m.online = true
	m.act(action{name: "team-answered", id: "2\x00Yes"})
	m.act(action{name: "team-cancel-confirmed", id: "ui"})
	if len(m.pending) != 0 {
		t.Fatalf("wrote on a stale team: %+v", m.pending)
	}
	m.online = false
	m.receive(result{req: protocol.Request{Op: "hello"}, Reply: protocol.Reply{Capabilities: teamOps}}, time.Now())
	if len(m.pending) != 1 || m.pending[0].Op != "team_get" {
		t.Fatalf("reconnect: %+v", m.pending)
	}
	m.act(action{name: "team-cancel-confirmed", id: "ui"})
	if len(m.pending) != 1 {
		t.Fatal("wrote before the team was fetched again")
	}
	reply(m, m.pending[0], sampleTeam())
	if !m.platform.fresh {
		t.Fatal("not fresh after fetch")
	}
	m.receive(result{req: protocol.Request{Op: "hello"}, Reply: protocol.Reply{Capabilities: []string{"list"}}}, time.Now())
	if m.platform != nil {
		t.Fatal("Platform survived losing delegation support")
	}
}

func TestOpenPlatformRefreshesOnList(t *testing.T) {
	m := teamModel()
	openTeam(t, m, sampleTeam())
	list := result{req: protocol.Request{Op: "list"}, Reply: protocol.Reply{Sessions: m.sessions}}
	m.receive(list, time.Now())
	m.receive(list, time.Now())
	req := only(t, m, "team_get")
	if req.ID != "MAIN" {
		t.Fatal(req)
	}
	changed := sampleTeam()
	changed.Version = 3
	changed.Assignments[0].State = "reported"
	reply(m, req, changed)
	if !strings.Contains(view(m), "plan v3") {
		t.Fatal(view(m))
	}
	m.receive(list, time.Now())
	only(t, m, "team_get")
	m.receive(result{req: protocol.Request{Op: "team_get", ID: "MAIN"}, Reply: protocol.Reply{Error: "team busy"}}, time.Now())
	if m.platform.refreshing || m.platform.fresh || !strings.Contains(view(m), "team busy") {
		t.Fatal("failed refresh left the team marked fresh")
	}
	m.receive(result{req: protocol.Request{Op: "list"}, Reply: protocol.Reply{Sessions: m.sessions[1:]}}, time.Now())
	if m.platform != nil || !strings.Contains(m.notice, "no longer listed") {
		t.Fatal("Platform stayed open without its Main")
	}
}

func TestEndParticipantsThroughEndTrack(t *testing.T) {
	m := teamModel()
	m.open("TRAIN")
	teamKeys(m, "ctrl+b", "x")
	if m.menu == nil || m.menu.Items[0].Label != "Cancel" || m.menu.Cursor != 0 {
		t.Fatalf("menu: %+v", m.menu)
	}
	teamKeys(m, "down", "enter")
	if req := only(t, m, "end_track"); req.ID != "TRAIN" {
		t.Fatalf("end: %+v", req)
	}
	m.changing = false
	m.open("MAIN")
	teamKeys(m, "ctrl+b", "x")
	if m.menu != nil || !strings.Contains(m.notice, "participants first") {
		t.Fatalf("offered ending a Main with participants: %q", m.notice)
	}
	m.sessions = []protocol.Session{m.sessions[0]}
	teamKeys(m, "ctrl+b", "x", "down", "enter")
	if req := only(t, m, "end_track"); req.ID != "MAIN" {
		t.Fatal(req)
	}
}

func TestEndFromPlatform(t *testing.T) {
	m := teamModel()
	openTeam(t, m, sampleTeam())
	m.platform.fresh = false
	teamKeys(m, "down", "enter", "x")
	if m.menu != nil {
		t.Fatal("End offered on a stale team")
	}
	m.platform.fresh = true
	teamKeys(m, "x")
	if m.menu == nil || m.active != "MAIN" {
		t.Fatal("no confirmation to end the participant")
	}
	teamKeys(m, "down", "enter")
	if req := only(t, m, "end_track"); req.ID != "CHILD" {
		t.Fatalf("end: %+v", req)
	}
	m.receive(result{req: protocol.Request{Op: "end_track", ID: "CHILD"}}, time.Now())
	if m.platform == nil || m.index("CHILD") >= 0 || m.active != "MAIN" {
		t.Fatal("ending a participant disturbed the Main's Platform")
	}
}

func TestTeamReplyValidation(t *testing.T) {
	get := protocol.Request{Op: "team_get", ID: "MAIN"}
	for _, tc := range []struct {
		req  protocol.Request
		team *protocol.Team
		ok   bool
	}{
		{get, nil, true},
		{get, &protocol.Team{Main: "MAIN"}, true},
		{get, &protocol.Team{Main: "OTHER"}, false},
		{protocol.Request{Op: "team_enable", ID: "MAIN"}, nil, false},
		{protocol.Request{Op: "team_answer", ID: "MAIN"}, &protocol.Team{Main: "MAIN"}, true},
		{protocol.Request{Op: "team_cancel", ID: "MAIN"}, &protocol.Team{Main: "X"}, false},
		{protocol.Request{Op: "team_dispatch", ID: "MAIN"}, nil, false},
	} {
		if got := validTeam(tc.req, protocol.Reply{Team: tc.team}); got != tc.ok {
			t.Errorf("%s %+v: %v", tc.req.Op, tc.team, got)
		}
	}
}

func TestPlatformTextIsSanitized(t *testing.T) {
	m := teamModel()
	team := sampleTeam()
	team.Assignments[0].Objective = "plain \x1b[31mred\x1b]0;owned\x07 text"
	team.Assignments[0].ID = "ui\x1b[2J"
	team.Messages[1].Options = []string{"Yes\x1b[H", "No"}
	openTeam(t, m, team)
	teamKeys(m, "down", "enter")
	if raw := m.View().Content; strings.Contains(strings.ReplaceAll(raw, "\x1b[", ""), "owned") || strings.Contains(raw, "2J") && strings.Contains(raw, "\x1b[2J") {
		t.Fatal("escape sequences reached the screen")
	}
	if got := view(m); !strings.Contains(got, "plain red text") {
		t.Fatal(got)
	}
	teamKeys(m, "esc", "2", "enter", "a")
	if m.menu == nil || strings.Contains(ansi.Strip(m.menu.View(palette, 60, 10)), "\x1b") {
		t.Fatal("menu")
	}
}

func TestPlatformLayout(t *testing.T) {
	states := map[string]func(*model){
		"loading":  func(m *model) { m.platform = &platform{main: "MAIN"} },
		"problem":  func(m *model) { m.platform = &platform{main: "MAIN", problem: "Core said no"} },
		"disabled": func(m *model) { m.platform = &platform{main: "MAIN", loaded: true, fresh: true} },
	}
	for i, name := range []string{"participants", "decisions", "plan", "activity", "assignment", "decision", "confirm"} {
		states[name] = func(m *model) {
			m.platform = &platform{main: "MAIN", loaded: true, fresh: true, team: sampleTeam(), tab: min(i, 3)}
			switch name {
			case "assignment":
				m.platform.detail, m.platform.subject = "assignment", "ui"
			case "decision":
				m.platform.detail, m.platform.event = "decision", 2
			case "confirm":
				m.platform.row = 1
				m.confirmCancel("ui")
			}
		}
	}
	for _, sz := range [][2]int{{128, 38}, {80, 24}, {60, 17}, {40, 10}, {36, 10}} {
		for name, setup := range states {
			t.Run(fmt.Sprint(sz, name), func(t *testing.T) {
				m := teamModel()
				m.width, m.height = sz[0], sz[1]
				setup(m)
				lines := strings.Split(m.View().Content, "\n")
				if len(lines) > m.height {
					t.Fatalf("%d rows in %d", len(lines), m.height)
				}
				for _, line := range lines {
					if w := lipgloss.Width(line); w > m.width {
						t.Fatalf("%d cols: %q", w, ansi.Strip(line))
					}
				}
				p := m.draw()
				if p.lines[m.height-4] != "" {
					t.Fatal("reserved footer row used")
				}
				for _, b := range p.hits {
					label := strings.TrimSpace(ansi.Strip(ansi.Cut(p.lines[b.y], b.x, b.x+b.w)))
					if label == "" || b.x+b.w > m.width {
						t.Errorf("%v is not visible", b)
					}
				}
				if name == "assignment" && sz[1] >= 24 && !strings.Contains(ansi.Strip(strings.Join(p.lines, "\n")), "Build the CSV UI") {
					t.Fatal("detail not shown")
				}
			})
		}
	}
}

func TestSmallScreenClosesPlatform(t *testing.T) {
	m := teamModel()
	openTeam(t, m, sampleTeam())
	m.Update(tea.WindowSizeMsg{Width: 30, Height: 8})
	if m.platform != nil {
		t.Fatal("Platform open on a screen too small for it")
	}
}

func TestNewParticipantCanBeOpenedOnceListed(t *testing.T) {
	m := teamModel()
	teamKeys(m, "ctrl+b", "p")
	if len(m.pending) != 2 || m.pending[0].Op != "list" || m.pending[1].Op != "team_get" {
		t.Fatalf("Platform should list sessions before asking for the team: %+v", m.pending)
	}
	m.pending = nil
	team := sampleTeam()
	team.Assignments = append(team.Assignments, protocol.Assignment{Brief: protocol.Brief{ID: "docs", Role: "side"}, State: "running", Session: "NEW"})
	m.listAt = time.Now().Add(time.Hour)
	reply(m, protocol.Request{Op: "team_get", ID: "MAIN"}, team)
	if !m.listAt.IsZero() {
		t.Fatal("a participant missing from the list did not trigger a refresh")
	}
	teamKeys(m, "down", "down", "down", "down", "down", "enter")
	if got := view(m); !strings.Contains(got, "NEW (not listed yet)") {
		t.Fatal(got)
	}
	teamKeys(m, "o")
	if m.platform == nil || m.active != "MAIN" || !m.listAt.IsZero() {
		t.Fatal("opened an unlisted session")
	}
	m.sessions = append(m.sessions, protocol.Session{ID: "NEW", State: "running", Main: "MAIN", Assignment: "docs"})
	teamKeys(m, "o")
	if m.active != "NEW" || m.platform != nil {
		t.Fatalf("active %q", m.active)
	}
}

func TestLongMainLabelKeepsColumnGap(t *testing.T) {
	m := teamModel()
	m.sessions[0].Track.Name = "Coordination of the whole CSV export programme"
	openTeam(t, m, sampleTeam())
	for _, width := range []int{128, 80, 60} {
		m.width = width
		for _, line := range strings.Split(view(m), "\n") {
			if strings.Contains(line, "Main ·") && (!strings.Contains(line, "… ") || strings.Contains(line, "…main")) {
				t.Fatalf("width %d: no gap before the role: %q", width, line)
			}
		}
	}
}

func TestDispatchConfirmationClosesWhenQueueChanges(t *testing.T) {
	m := teamModel()
	openTeam(t, m, sampleTeam())
	teamKeys(m, "d")
	more := sampleTeam()
	more.Assignments = append(more.Assignments, protocol.Assignment{Brief: protocol.Brief{ID: "extra", Role: "side"}, State: "queued"})
	reply(m, protocol.Request{Op: "team_get", ID: "MAIN"}, more)
	if m.menu != nil {
		t.Fatal("confirmation for 1 queued stayed open with 2 queued")
	}
}

func TestVanishedMainClosesItsConfirmation(t *testing.T) {
	m := teamModel()
	openTeam(t, m, sampleTeam())
	teamKeys(m, "d")
	m.open("CHILD")
	m.platform = &platform{main: "MAIN", loaded: true, fresh: true, team: sampleTeam()}
	m.menu = &menu{}
	m.receive(result{req: protocol.Request{Op: "list"}, Reply: protocol.Reply{Sessions: m.sessions[1:]}}, time.Now())
	if m.platform != nil || m.menu != nil {
		t.Fatal("confirmation left over")
	}
}

func TestRetiredParticipantDoesNotSpinTheList(t *testing.T) {
	m := teamModel()
	openTeam(t, m, sampleTeam())
	team := sampleTeam()
	team.Assignments[3].Session = "GONE"
	m.listAt = time.Now().Add(time.Hour)
	reply(m, protocol.Request{Op: "team_get", ID: "MAIN"}, team)
	if !m.listAt.IsZero() {
		t.Fatal("no list for a new unlisted session")
	}
	m.listAt = time.Now().Add(time.Hour)
	reply(m, protocol.Request{Op: "team_get", ID: "MAIN"}, team)
	reply(m, protocol.Request{Op: "team_get", ID: "MAIN"}, team)
	if m.listAt.IsZero() {
		t.Fatal("list polled again for a session it already looked for")
	}
}
