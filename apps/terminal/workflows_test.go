package main

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/bluegardenproject/tracks/packages/protocol"
	"github.com/charmbracelet/x/ansi"
)

func TestWorkflowForm(t *testing.T) {
	m := withStations()
	m.workflows = true
	a := protocol.WorkflowAction{
		Title: "Inspect PR", ID: "github/review", Grant: "approval", Input: "link", Label: "Review URL", Digest: "pin", Engine: "claude",
	}
	st := &m.config.Stations[1]
	st.Actions = []protocol.WorkflowAction{a}
	m.quick()
	if strings.Contains(ansi.Strip(m.View().Content), a.Title) {
		t.Fatal("workflow offered on unsupported engine")
	}
	st.Agent = protocol.Agent{Engine: a.Engine}
	m.quick()
	if !strings.Contains(ansi.Strip(m.View().Content), a.Title) {
		t.Fatal("missing Station action")
	}
	m.menu = nil
	m.act(action{"workflow", a.Grant})
	m.Update(tea.PasteMsg{Content: "https://example.org"})
	if len(m.pending) != 0 || !strings.Contains(ansi.Strip(m.View().Content), a.Label) {
		t.Fatal("paste escaped the generated form or missing input label")
	}
	st.Actions[0].Grant = "new"
	m.receive(result{req: protocol.Request{Op: "list"}, Reply: protocol.Reply{Settings: m.config, Sessions: m.sessions}}, time.Now())
	if m.settings != nil || len(m.pending) != 0 {
		t.Fatal("form survived a changed approval")
	}
	m.act(action{"workflow", "new"})
	m.Update(tea.PasteMsg{Content: "https://example.org"})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(m.pending) != 1 {
		t.Fatalf("unexpected pending requests: %+v", m.pending)
	}
	req := m.pending[0]
	if req.Op != "start_workflow" || req.StationID != "a" || req.Name != a.ID || req.Inputs["link"] != "https://example.org" ||
		req.Grant != "new" || req.Digest != a.Digest {
		t.Fatalf("wrong workflow launch: %+v", req)
	}
	m.receive(result{req: req, err: errors.New("lost reply")}, time.Now())
	if len(m.pending) != 0 || m.settings != nil || !strings.Contains(m.notice, "uncertain") {
		t.Fatal("retained uncertain workflow launch")
	}
}

func TestRunNavigation(t *testing.T) {
	m := withStations()
	r := protocol.Run{ID: "one", StationID: "a", Title: "Inspect PR", State: "running", Steps: []string{"Fetch", "Inspect"}, Current: 1}
	m.syncRuns([]protocol.Run{r})
	m.selectStation("default")
	if strings.Contains(ansi.Strip(m.View().Content), r.Title) {
		t.Fatal("showed another Station's workflow")
	}
	m.selectStation("a")
	m.move(1)
	m.key(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.run == nil || m.run.ID != r.ID || !strings.Contains(ansi.Strip(m.View().Content), "Fetch · running") {
		t.Fatal("run did not open")
	}
	m.pending = nil
	m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: 10, Y: m.height - 2})
	if m.menu == nil {
		t.Fatal("no cancellation confirmation")
	}
	m.key(tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(m.pending) != 0 {
		t.Fatal("run cancelled by default")
	}
	r.State, r.Current = "completed", 2
	m.syncRuns([]protocol.Run{r})
	if len(m.pending) != 1 || m.pending[0].Op != "get_run" {
		t.Fatal("did not fetch completed report")
	}
	r.Report = strings.Repeat("line\x1b]0;hidden\a\n", 40) + "last line"
	m.receive(result{req: m.pending[0], Reply: protocol.Reply{Run: &r}}, time.Now())
	m.width, m.height = 36, 10
	m.scrollRun(1000)
	view := m.View().Content
	if strings.Contains(view, "hidden") || !strings.Contains(view, "last line") || lipgloss.Width(view) > m.width {
		t.Fatalf("unsafe or inaccessible report: %s", view)
	}
	m.key(tea.KeyPressMsg{Code: tea.KeyEsc})
	if m.run != nil || m.selected != r.ID || m.stationID != "a" {
		t.Fatal("lost selection on return")
	}
}
