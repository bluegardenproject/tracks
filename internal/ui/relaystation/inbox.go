package relaystation

import (
	"slices"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/internal/decision"
	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/ui/widget"
)

// Actions are what the inbox's and merge plans' buttons do: Answer
// sends the user's answer to a decision; Chat switches to the track's
// window, leaving the decision open; CancelPlan cancels a merge plan;
// Open opens a link in the browser. Any nil does nothing.
type Actions struct {
	Answer     func(number int64, a decision.Answer) error
	Chat       func() error
	CancelPlan func(planID int64) error
	Open       func(url string) error
}

// inbox is the open decisions, above the relay: one shown at a time,
// its option buttons, Chat about this, and a reply field.
type inbox struct {
	decisions []decision.Decision
	current   int  // the decision shown
	focused   bool // the keys go to the inbox, not the relay
	// control is the focused control: an option's button, then Chat
	// about this, then the reply field.
	control int
	reply   textinput.Model
	unfold  bool // the whole body shows
	sending bool
	notice  string // why the last answer failed
}

type answeredMsg struct{ err error }

// InboxKeys are the inbox's keys, for the hint row.
var InboxKeys = []widget.KeyHelp{
	{Key: "←/→", Help: "choose"}, {Key: "Enter", Help: "answer"}, {Key: "↓", Help: "reply"}, {Key: "Tab", Help: "relay"},
	{Key: "b", Help: "body"}, {Key: "Esc/q", Help: "close"},
}

func newInbox() inbox {
	return inbox{reply: widget.NewInput(relay.MaxBody, "Reply in your words, Enter sends")}
}

// WithActions is m with the inbox's buttons doing a's.
func (m Model) WithActions(a Actions) Model {
	m.acts = a
	return m
}

func (in inbox) shown() (decision.Decision, bool) {
	if in.current < 0 || in.current >= len(in.decisions) {
		return decision.Decision{}, false
	}
	return in.decisions[in.current], true
}

// chat and replyField are the controls after the options.
func (in inbox) chat() int       { d, _ := in.shown(); return len(d.Options) }
func (in inbox) replyField() int { return in.chat() + 1 }

// loadDecisions takes in the open decisions: the one shown stays while
// it's open, and the inbox takes the keys when the first one arrives.
func (m Model) loadDecisions(ds []decision.Decision) Model {
	in := &m.inbox
	was, had := in.shown()
	first := len(in.decisions) == 0 && len(ds) > 0
	in.decisions = ds
	in.current = slices.IndexFunc(ds, func(d decision.Decision) bool { return had && d.ID == was.ID })
	if in.current < 0 {
		in.current = 0
		in.control, in.unfold, in.notice = 0, false, ""
		in.reply.SetValue("")
		in.reply.Blur()
	}
	switch {
	case len(ds) == 0:
		in.focused = false
		in.reply.Blur()
	case first:
		in.focused = true
		m.plans.focused = false
	}
	in.control = min(in.control, in.replyField())
	m.top = min(m.top, m.maxTop())
	return m
}

// inboxKey handles key while the inbox has the keys.
func (m Model) inboxKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	in := &m.inbox
	key := msg.String()
	if in.control == in.replyField() {
		switch key {
		case "ctrl+c":
			return m, tea.Quit
		case "esc", "up", "shift+tab":
			in.control = 0
			in.reply.Blur()
			return m, nil
		case "tab":
			in.reply.Blur()
			in.focused, in.control = false, 0
			m.plans.focused = len(m.plans.plans) > 0
			return m, nil
		case "enter":
			return m.answer(-1)
		}
		var cmd tea.Cmd
		in.reply, cmd = widget.UpdateInput(in.reply, msg)
		return m, cmd
	}
	switch key {
	case "esc", "q", "ctrl+c":
		return m, tea.Quit
	case "tab":
		in.focused = false
		m.plans.focused = len(m.plans.plans) > 0
	case "left", "h", "shift+tab":
		in.control = max(0, in.control-1)
	case "right", "l":
		in.control = min(in.chat(), in.control+1)
	case "down", "j":
		in.control = in.replyField()
		return m, in.reply.Focus()
	case "[":
		m = m.showDecision(in.current - 1)
	case "]":
		m = m.showDecision(in.current + 1)
	case "b":
		in.unfold = !in.unfold
	case "enter":
		return m.press(in.control)
	}
	// The inbox's height may have changed, and the relay's end with it.
	m.top = min(m.top, m.maxTop())
	return m, nil
}

// showDecision shows decision i, its controls from the start.
func (m Model) showDecision(i int) Model {
	in := &m.inbox
	if i < 0 || i >= len(in.decisions) || i == in.current {
		return m
	}
	in.current, in.control, in.unfold, in.notice = i, 0, false, ""
	in.reply.SetValue("")
	in.reply.Blur()
	return m
}

// press does control's: answers with an option, or chats.
func (m Model) press(control int) (tea.Model, tea.Cmd) {
	in := &m.inbox
	switch {
	case control == in.chat():
		if m.acts.Chat == nil {
			return m, nil
		}
		chat := m.acts.Chat
		return m, func() tea.Msg {
			if err := chat(); err != nil {
				return answeredMsg{err}
			}
			return tea.QuitMsg{}
		}
	case control == in.replyField():
		in.control = control
		return m, in.reply.Focus()
	}
	return m.answer(control)
}

// answer sends the shown decision's answer: option i, -1 for none, and
// the reply typed.
func (m Model) answer(option int) (tea.Model, tea.Cmd) {
	in := &m.inbox
	d, ok := in.shown()
	if !ok || in.sending || m.acts.Answer == nil {
		return m, nil
	}
	a := decision.Answer{Reply: in.reply.Value()}
	if option >= 0 && option < len(d.Options) {
		a.Option = d.Options[option]
	}
	if err := decision.CheckAnswer(d, a); err != nil {
		in.notice = err.Error()
		return m, nil
	}
	in.sending, in.notice = true, ""
	send, number := m.acts.Answer, d.ID
	return m, func() tea.Msg { return answeredMsg{send(number, a)} }
}

// answered takes in how an answer went: the decision leaves the inbox
// with the next load; a failure is said.
func (m Model) answered(msg answeredMsg) Model {
	in := &m.inbox
	in.sending = false
	if msg.err != nil {
		in.notice = msg.err.Error()
		return m
	}
	in.reply.SetValue("")
	in.reply.Blur()
	in.control = 0
	return m
}

// inboxLinkAt is the link of the decision drawn at x, y of the popup, ""
// for none.
func (m Model) inboxLinkAt(x, y int) string {
	h := m.inboxHeight()
	if h == 0 || m.err != "" || y < 1 || y >= h-1 {
		return ""
	}
	for _, l := range m.drawInbox().links {
		if l.row == y-1 && x-2 >= l.x0 && x-2 < l.x1 {
			return l.link
		}
	}
	return ""
}
