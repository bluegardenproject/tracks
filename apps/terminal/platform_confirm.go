package main

import (
	"fmt"
	"strconv"

	"github.com/bluegardenproject/tracks/internal/ui/widget"
	"github.com/bluegardenproject/tracks/packages/protocol"
)

// Every confirmation lists Back first, so Enter and a stray click do nothing.
func (m *model) teamMenu(title string, items []widget.PickerItem, actions []action, outdated func(*platform) bool) {
	if !m.platformReady() {
		m.notice = "Waiting for Core's current team"
		return
	}
	m.menu = &menu{Picker: widget.NewPicker(title, append([]widget.PickerItem{{Label: "Back"}}, items...), -1),
		actions: append([]action{{name: "cancel"}}, actions...), outdated: outdated}
}

func (m *model) confirmEnable() {
	p := m.platform
	if p.team != nil {
		return
	}
	engine := "Main's engine and model"
	if i := m.index(p.main); i >= 0 && m.sessions[i].Track != nil {
		t := m.sessions[i].Track
		engine = agentLabel(protocol.Agent{Engine: t.Engine, Model: t.Model})
	}
	m.teamMenu("Enable delegation for "+m.mainLabel()+"?", []widget.PickerItem{{
		Label:  "Enable delegation",
		Detail: fmt.Sprintf("≤%d live, ≤%d total · uses %s · may incur charges", enableLive, enableTotal, engine),
	}}, []action{{name: "team-enable-confirmed", id: p.main}}, func(p *platform) bool { return p.team != nil })
}

func (m *model) confirmDispatch() {
	p := m.platform
	n := p.queued()
	if n == 0 {
		m.notice = "Nothing queued"
		return
	}
	m.teamMenu("Start queued work?", []widget.PickerItem{{
		Label:  fmt.Sprintf("Start %d queued", n),
		Detail: "Uses Main's engine and model · may incur charges",
	}}, []action{{name: "team-dispatch-confirmed"}}, func(p *platform) bool { return p.queued() != n })
}

func (m *model) confirmCancel(id string) {
	p := m.platform
	a, ok := p.assignment(id)
	if !ok || !cancellable(a) {
		m.notice = "Only queued, running or reported assignments can be cancelled"
		return
	}
	m.teamMenu("Cancel assignment "+a.ID+"?", []widget.PickerItem{{
		Label:  "Cancel assignment",
		Detail: "Does not stop its session; use End to stop it",
	}}, []action{{name: "team-cancel-confirmed", id: a.ID}}, func(p *platform) bool {
		a, ok := p.assignment(id)
		return !ok || !cancellable(a)
	})
}

func (m *model) confirmAnswer() {
	p := m.platform
	d, ok := p.currentDecision()
	if !ok {
		m.notice = "No pending decision selected"
		return
	}
	if len(d.Options) == 0 {
		m.notice = "No choices offered; answer in the Main's conversation"
		return
	}
	var items []widget.PickerItem
	var actions []action
	for _, o := range d.Options {
		items = append(items, widget.PickerItem{Label: o})
		actions = append(actions, action{name: "team-answered", id: fmt.Sprintf("%d\x00%s", d.Number, o)})
	}
	m.teamMenu(fmt.Sprintf("Answer #%d from %s", d.Number, d.From), items, actions,
		func(p *platform) bool { _, ok := p.pending(d.Number); return !ok })
}

func (m *model) platformKey(key string) {
	p := m.platform
	switch key {
	case "esc":
		m.act(action{name: "team-back"})
	case "tab", "right", "l", "shift+tab", "left", "h":
		if p.detail == "" && p.team != nil {
			step := 1
			if key == "shift+tab" || key == "left" || key == "h" {
				step = tabCount - 1
			}
			m.act(action{name: "team-tab", id: strconv.Itoa((p.tab + step) % tabCount)})
		}
	case "1", "2", "3", "4":
		m.act(action{name: "team-tab", id: strconv.Itoa(int(key[0] - '1'))})
	case "up", "k":
		m.teamMove(-1)
	case "down", "j":
		m.teamMove(1)
	case "pgup":
		m.teamMove(-m.teamRows())
	case "pgdown":
		m.teamMove(m.teamRows())
	case "enter":
		m.act(action{name: "team-enter"})
	case "o":
		m.act(action{name: "team-open", id: m.openTarget()})
	case "a":
		m.act(action{name: "team-answer"})
	case "c":
		if a, ok := p.current(); ok {
			m.act(action{name: "team-cancel", id: a.ID})
		}
	case "x":
		if a, ok := p.current(); ok {
			m.act(action{name: "team-end", id: m.participant(a)})
		}
	case "d":
		m.act(action{name: "team-dispatch"})
	case "e":
		m.act(action{name: "team-enable"})
	}
}
