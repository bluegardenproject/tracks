package relaystation

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/internal/decision"
	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/theme"
	"github.com/bluegardenproject/tracks/internal/ui/widget"
)

var (
	right = tea.KeyPressMsg{Code: tea.KeyRight}
	tab   = tea.KeyPressMsg{Code: tea.KeyTab}
)

func merge(id int64) decision.Decision {
	return decision.Decision{ID: id, Track: "r", Asker: decision.AgentAsker, State: decision.Open, At: now,
		Question: "Merge #283 first?", Body: "The order: #283, #284.", Options: []string{"Approve", "Deny"},
		Refs: relay.Refs{PRs: []string{"https://github.com/acme/api/pull/283"}}}
}

// answers records what the inbox's buttons send.
type answers struct {
	sent  []decision.Answer
	chats int
	fail  error
}

func inboxRun(rec *answers, w, h int, msgs ...tea.Msg) Model {
	var m tea.Model = New(theme.Default(), func() time.Time { return now }).WithActions(Actions{
		Answer: func(_ int64, a decision.Answer) error { rec.sent = append(rec.sent, a); return rec.fail },
		Chat:   func() error { rec.chats++; return nil },
	})
	m, _ = m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	for _, msg := range msgs {
		var cmd tea.Cmd
		m, cmd = m.Update(msg)
		// Run what a key started, as the program would.
		for cmd != nil {
			out := cmd()
			if _, quit := out.(tea.QuitMsg); quit || out == nil {
				break
			}
			if _, ok := out.(answeredMsg); !ok {
				break
			}
			m, cmd = m.Update(out)
		}
	}
	return m.(Model)
}

func withDecisions(ds ...decision.Decision) Loaded {
	l := relayLog
	l.Decisions = ds
	return l
}

func TestTheInboxShowsTheDecisionAboveTheRelay(t *testing.T) {
	out := plain(inboxRun(&answers{}, 80, 40, withDecisions(merge(3))))
	for _, want := range []string{"Your decision · #3", "Merge #283 first?", "The order: #283, #284.", "PR acme/api#283",
		"Approve", "Deny", "Chat about this", "Reply", "Relay Station · 4 messages", "Because."} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	if strings.Index(out, "Merge #283 first?") > strings.Index(out, "Relay Station") {
		t.Errorf("the decision should come first:\n%s", out)
	}
	if out := plain(inboxRun(&answers{}, 80, 40, withDecisions(merge(3), merge(4)))); !strings.Contains(out, "1 of 2") {
		t.Errorf("two decisions should say which:\n%s", out)
	}
	if out := plain(inboxRun(&answers{}, 80, 40, relayLog)); strings.Contains(out, "Your decision") {
		t.Errorf("no decisions, no inbox:\n%s", out)
	}
}

func TestTheInboxAnswers(t *testing.T) {
	rec := &answers{}
	inboxRun(rec, 80, 40, withDecisions(merge(3)), right, enter)
	if len(rec.sent) != 1 || rec.sent[0].Option != "Deny" || rec.sent[0].Reply != "" {
		t.Errorf("Enter on Deny sent %+v", rec.sent)
	}

	rec = &answers{}
	keys := []tea.Msg{withDecisions(merge(3)), down}
	for _, r := range "Wait for CI" {
		keys = append(keys, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	m := inboxRun(rec, 80, 40, append(keys, enter)...)
	if len(rec.sent) != 1 || rec.sent[0].Option != "" || rec.sent[0].Reply != "Wait for CI" {
		t.Errorf("a reply sent %+v", rec.sent)
	}
	if m.inbox.reply.Value() != "" {
		t.Errorf("the reply stays after it was sent: %q", m.inbox.reply.Value())
	}

	rec = &answers{}
	keys = []tea.Msg{withDecisions(merge(3)), down, tea.KeyPressMsg{Code: 'q', Text: "q"}, up, enter}
	inboxRun(rec, 80, 40, keys...)
	if len(rec.sent) != 1 || rec.sent[0].Option != "Approve" || rec.sent[0].Reply != "q" {
		t.Errorf("Approve with the reply typed sent %+v; q in the field is text, not close", rec.sent)
	}

	rec = &answers{fail: errors.New("only the user answers a decision, in the Relay Station")}
	if out := plain(inboxRun(rec, 80, 40, withDecisions(merge(3)), enter)); !strings.Contains(out, "only the user answers") {
		t.Errorf("a refused answer should say why:\n%s", out)
	}
	rec = &answers{}
	if out := plain(inboxRun(rec, 80, 40, withDecisions(merge(3)), down, enter)); len(rec.sent) != 0 ||
		!strings.Contains(out, "chooses an option or says something") {
		t.Errorf("an empty reply sent %+v:\n%s", rec.sent, out)
	}
}

func TestChatAboutThis(t *testing.T) {
	rec := &answers{}
	_, cmd := inboxRun(rec, 80, 40, withDecisions(merge(3)), right, right).Update(enter)
	if cmd == nil {
		t.Fatal("Chat about this did nothing")
	}
	if _, quit := cmd().(tea.QuitMsg); !quit || rec.chats != 1 || len(rec.sent) != 0 {
		t.Errorf("Chat about this: chats %d, sent %+v; want the window switched, the popup closed, nothing answered", rec.chats, rec.sent)
	}
}

func TestTabMovesBetweenTheInboxAndTheRelay(t *testing.T) {
	m := inboxRun(&answers{}, 80, 40, withDecisions(merge(3)))
	if !m.inbox.focused {
		t.Fatal("the inbox should take the keys when a decision arrives")
	}
	m = inboxRun(&answers{}, 80, 40, withDecisions(merge(3)), tab, up)
	if m.inbox.focused || m.selected != 2 {
		t.Errorf("after Tab, ↑ should move in the relay: focused %v, selected %d", m.inbox.focused, m.selected)
	}
	m = inboxRun(&answers{}, 80, 40, withDecisions(merge(3)), tab, tab)
	if !m.inbox.focused {
		t.Error("Tab again should go back to the inbox")
	}
	// An answered decision leaves; the relay takes the keys again.
	m = inboxRun(&answers{}, 80, 40, withDecisions(merge(3)), withDecisions())
	if m.inbox.focused || strings.Contains(plain(m), "Your decision") {
		t.Errorf("without decisions: focused %v\n%s", m.inbox.focused, plain(m))
	}
}

func TestClicksOnTheInbox(t *testing.T) {
	rec := &answers{}
	m := inboxRun(rec, 80, 40, withDecisions(merge(3)))
	lines := strings.Split(plain(m), "\n")
	for y, line := range lines {
		if x := strings.Index(line, " Deny "); x >= 0 {
			inboxRun(rec, 80, 40, withDecisions(merge(3)), tea.MouseClickMsg{X: len([]rune(line[:x])) + 1, Y: y, Button: tea.MouseLeft})
			break
		}
	}
	if len(rec.sent) != 1 || rec.sent[0].Option != "Deny" {
		t.Errorf("a click on Deny sent %+v", rec.sent)
	}
	// A click in the relay still opens a message, below the inbox.
	m = inboxRun(&answers{}, 80, 60, withDecisions(merge(3)))
	for y, line := range strings.Split(plain(m), "\n") {
		if strings.Contains(line, "line 1") {
			m = inboxRun(&answers{}, 80, 60, withDecisions(merge(3)), tea.MouseClickMsg{X: 4, Y: y, Button: tea.MouseLeft})
			break
		}
	}
	if !m.open[2] {
		t.Errorf("a click on message 2's body should open it:\n%s", plain(m))
	}
}

func TestALongBodyFolds(t *testing.T) {
	d := merge(3)
	d.Body = long(40)
	m := inboxRun(&answers{}, 80, 40, withDecisions(d))
	if out := plain(m); !strings.Contains(out, "more lines · b shows all") || strings.Contains(out, "line 40") {
		t.Errorf("a long body should fold:\n%s", out)
	}
	if !strings.Contains(plain(m), "Relay Station") {
		t.Errorf("the relay should stay on screen:\n%s", plain(m))
	}
	m = inboxRun(&answers{}, 80, 60, withDecisions(d), tea.KeyPressMsg{Code: 'b', Text: "b"})
	if out := plain(m); !strings.Contains(out, "line 30") {
		t.Errorf("b should show more of it:\n%s", out)
	}
}

func TestABodysOwnIndentStays(t *testing.T) {
	d := merge(3)
	d.Body = "The order:\n  - #283\n  - #284"
	out := plain(inboxRun(&answers{}, 80, 40, withDecisions(d)))
	col := func(text string) int {
		for _, line := range strings.Split(out, "\n") {
			if i := strings.Index(line, text); i >= 0 {
				return len([]rune(line[:i]))
			}
		}
		t.Fatalf("%q not drawn:\n%s", text, out)
		return -1
	}
	if col("- #283") != col("The order:")+2 {
		t.Errorf("an indented body line should keep its indent under the inbox's:\n%s", out)
	}
}

func TestAnErrorHidesTheInbox(t *testing.T) {
	rec := &answers{}
	m := inboxRun(rec, 80, 40, withDecisions(merge(3)), Loaded{Err: errors.New("the daemon stopped")}, enter)
	if len(rec.sent) != 0 || strings.Contains(plain(m), "Your decision") {
		t.Errorf("with the relay unreadable, Enter sent %+v:\n%s", rec.sent, plain(m))
	}
}

func TestManyOptionsWrap(t *testing.T) {
	d := merge(3)
	d.Options = []string{"Merge #283, then #284", "Merge #284, then #283", "Merge both at once", "Hold both", "Close #284"}
	rec := &answers{}
	m := inboxRun(rec, 60, 40, withDecisions(d))
	out := plain(m)
	for _, o := range append(d.Options, "Chat about this") {
		if !strings.Contains(out, " "+o+" ") {
			t.Errorf("option %q cut off:\n%s", o, out)
		}
	}
	for y, line := range strings.Split(out, "\n") {
		if x := strings.Index(line, " Close #284 "); x >= 0 {
			inboxRun(rec, 60, 40, withDecisions(d), tea.MouseClickMsg{X: len([]rune(line[:x])) + 1, Y: y, Button: tea.MouseLeft})
		}
	}
	if len(rec.sent) != 1 || rec.sent[0].Option != "Close #284" {
		t.Errorf("a click on a button of the second row sent %+v", rec.sent)
	}
}

func TestTheRelayFollowsWhenADecisionArrives(t *testing.T) {
	m := inboxRun(&answers{}, 80, 30, relayLog, withDecisions(merge(3)))
	if !m.atEnd() || !strings.Contains(plain(m), "Because.") {
		t.Errorf("the relay at its end should stay there as the inbox opens:\n%s", plain(m))
	}
}

func TestAShortPopupKeepsTheRelay(t *testing.T) {
	d := merge(3)
	d.Question = strings.Repeat("Which of these should go first? ", 8)
	d.Options = []string{"Merge #283, then #284", "Merge #284, then #283", "Merge both at once", "Hold both"}
	for _, h := range []int{12, 16, 20} {
		m := inboxRun(&answers{}, 50, h, withDecisions(d))
		lines := strings.Split(plain(m), "\n")
		if len(lines) != h || !strings.Contains(plain(m), "Relay Station") || m.rows() < minRelayRows {
			t.Errorf("height %d: %d lines, relay rows %d:\n%s", h, len(lines), m.rows(), plain(m))
		}
	}
}

func TestAPasteGoesIntoTheReply(t *testing.T) {
	rec := &answers{}
	inboxRun(rec, 80, 40, withDecisions(merge(3)), down, tea.PasteMsg{Content: "https://github.com/acme/api/pull/284"}, enter)
	if len(rec.sent) != 1 || rec.sent[0].Reply != "https://github.com/acme/api/pull/284" {
		t.Errorf("a pasted reply sent %+v", rec.sent)
	}
	rec = &answers{}
	inboxRun(rec, 80, 40, withDecisions(merge(3)), down, tea.ClipboardMsg{Content: "https://github.com/acme/api/pull/285"}, enter)
	if len(rec.sent) != 1 || rec.sent[0].Reply != "https://github.com/acme/api/pull/285" {
		t.Errorf("a clipboard reply sent %+v", rec.sent)
	}
	m := inboxRun(&answers{}, 80, 40, withDecisions(merge(3)), down)
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'v', Mod: tea.ModCtrl})
	if cmd == nil {
		t.Error("ctrl+v in the reply field returned no clipboard command")
	}
}

func TestTheInboxFrameIsAccentColoured(t *testing.T) {
	m := inboxRun(&answers{}, 80, 40, withDecisions(merge(3)), tab)
	top := func(border theme.Token) string {
		lines := m.drawInbox().lines
		return widget.BorderTitledFrame(m.palette, m.inboxTitle(), lines, m.width, len(lines)+2, border)[0]
	}
	if top(theme.BorderAccent) == top(theme.OverlayBorder) {
		t.Fatal("the test can't tell the colours apart")
	}
	if got := m.inboxFrame()[0]; got != top(theme.BorderAccent) {
		t.Errorf("unfocused, the inbox frame should use the accent colour: %q", got)
	}
	m = inboxRun(&answers{}, 80, 40, withDecisions(merge(3)))
	if got := m.inboxFrame()[0]; got != top(theme.BorderFocus) {
		t.Errorf("focused, the inbox frame should use the focus colour: %q", got)
	}
}
