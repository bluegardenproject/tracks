package relaystation

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/theme"
)

const (
	prLink  = "https://github.com/acme/api/pull/12"
	urlLink = "https://app.datadoghq.eu/logs?query=service%3Aapi"
)

type opened struct {
	mu    sync.Mutex
	links []string
	err   error
}

func (o *opened) open(link string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.links = append(o.links, link)
	return o.err
}

func linked(o *opened, refs relay.Refs, msgs ...tea.Msg) Model {
	var m tea.Model = New(theme.Default(), func() time.Time { return now }).WithActions(Actions{Open: o.open})
	m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 30})
	m, _ = m.Update(Loaded{Messages: []relay.Message{{ID: 1, From: "side-1", To: relay.TrackHandle, Kind: relay.Report,
		Body: "x\n" + long(8), At: now, Refs: refs}}})
	var cmd tea.Cmd
	for _, msg := range msgs {
		m, cmd = m.Update(msg)
		m = settle(m, cmd)
	}
	return m.(Model)
}

// settle runs cmd and feeds what it gives back, as the program would.
func settle(m tea.Model, cmd tea.Cmd) tea.Model {
	if cmd == nil {
		return m
	}
	if msg, ok := cmd().(openedMsg); ok {
		m, _ = m.Update(msg)
	}
	return m
}

func keyOf(s string) tea.KeyPressMsg { return tea.KeyPressMsg{Code: rune(s[0]), Text: s} }

// at is the click on the first text of the screen that matches want.
func at(t *testing.T, m Model, want string) tea.MouseClickMsg {
	t.Helper()
	for y, l := range strings.Split(osc.ReplaceAllString(plain(m), ""), "\n") {
		if x := strings.Index(l, want); x >= 0 {
			return tea.MouseClickMsg{Button: tea.MouseLeft, X: len([]rune(l[:x])), Y: y}
		}
	}
	t.Fatalf("%q isn't on the screen:\n%s", want, osc.ReplaceAllString(plain(m), ""))
	return tea.MouseClickMsg{}
}

func TestPlainClickOnALinkOpensItAndDoesNotFold(t *testing.T) {
	var o opened
	refs := relay.Refs{PRs: []string{prLink}, URLs: []string{urlLink}}
	m := linked(&o, refs)
	wasOpen := m.open[1]
	for _, tc := range []struct{ text, link string }{{"PR acme/api#12", prLink}, {"app.datadoghq.eu/logs", urlLink}} {
		click := at(t, m, tc.text)
		click.X += 3
		m = linked2(m, click)
		if got := o.links[len(o.links)-1]; got != tc.link {
			t.Errorf("a click on %q opened %q, want %q", tc.text, got, tc.link)
		}
	}
	if m.open[1] != wasOpen {
		t.Error("a click on a link folded or unfolded the message")
	}
	// Off the link, on the same message: it toggles, and opens nothing.
	n := len(o.links)
	click := at(t, m, "@side-1")
	m = linked2(m, click)
	if m.open[1] == wasOpen || len(o.links) != n {
		t.Errorf("a click elsewhere on the message: open %v, links %v", m.open, o.links)
	}
}

func linked2(m Model, msg tea.Msg) Model {
	next, cmd := m.Update(msg)
	return settle(next, cmd).(Model)
}

func TestNoClickOnTheRightOfALinkOpensIt(t *testing.T) {
	var o opened
	m := linked(&o, relay.Refs{PRs: []string{prLink}})
	click := at(t, m, "PR acme/api#12")
	click.X += len("PR acme/api#12")
	linked2(m, click)
	if len(o.links) != 0 {
		t.Errorf("a click past the link opened %v", o.links)
	}
}

func TestURLRefIsShownShortenedAsALink(t *testing.T) {
	var o opened
	m := linked(&o, relay.Refs{URLs: []string{urlLink}})
	if out := osc.ReplaceAllString(plain(m), ""); !strings.Contains(out, "app.datadoghq.eu/logs…") || strings.Contains(out, "service") {
		t.Errorf("the URL isn't shown shortened:\n%s", out)
	}
	if raw := m.render(); !strings.Contains(raw, "\x1b]8;;"+urlLink) {
		t.Errorf("the URL isn't a hyperlink: %q", raw)
	}
}

func TestOOpensTheOneLinkOfTheSelectedMessage(t *testing.T) {
	var o opened
	linked(&o, relay.Refs{PRs: []string{prLink}, Files: []string{"a.go"}}, keyOf("o"))
	if !slices.Equal(o.links, []string{prLink}) {
		t.Errorf("o opened %v", o.links)
	}
}

func TestONamesNoLinkAndErrorsInline(t *testing.T) {
	var o opened
	m := linked(&o, relay.Refs{Files: []string{"a.go"}}, keyOf("o"))
	if len(o.links) != 0 || !strings.Contains(plain(m), "This message has no link.") {
		t.Errorf("no link: opened %v\n%s", o.links, plain(m))
	}
	m = linked2(m, down)
	if strings.Contains(plain(m), "no link.") {
		t.Error("the notice stays after a key")
	}
	o = opened{err: errors.New("xdg-open failed: no browser")}
	m = linked(&o, relay.Refs{PRs: []string{prLink}}, keyOf("o"))
	if !strings.Contains(plain(m), "Couldn't open the link: xdg-open failed: no browser") {
		t.Errorf("the error isn't shown:\n%s", plain(m))
	}
}

func TestOPicksOfSeveralLinks(t *testing.T) {
	var o opened
	refs := relay.Refs{PRs: []string{prLink}, URLs: []string{urlLink, "https://example.com/c"}}
	m := linked(&o, refs, keyOf("o"))
	out := osc.ReplaceAllString(plain(m), "")
	if !strings.Contains(out, "Open a link") || !strings.Contains(out, "1 ") || !strings.Contains(out, "3 example.com/c") || len(o.links) != 0 {
		t.Fatalf("the picker isn't shown:\n%s", out)
	}
	for _, line := range strings.Split(out, "\n") {
		if w := len([]rune(line)); w > 80 {
			t.Errorf("a line is %d wide: %q", w, line)
		}
	}
	// 1-9 open.
	linked(&o, refs, keyOf("o"), keyOf("2"))
	if !slices.Equal(o.links, []string{urlLink}) {
		t.Errorf("2 opened %v", o.links)
	}
	// Up/down and Enter.
	o = opened{}
	linked(&o, refs, keyOf("o"), down, down, enter)
	if !slices.Equal(o.links, []string{"https://example.com/c"}) {
		t.Errorf("down, down, Enter opened %v", o.links)
	}
	// A key with no link opens nothing and closes it.
	o = opened{}
	m = linked(&o, refs, keyOf("o"), keyOf("9"))
	if len(o.links) != 0 || m.pick != nil {
		t.Errorf("9: opened %v, picker %v", o.links, m.pick)
	}
	// Esc closes it, and the Station stays.
	m = linked(&o, refs, keyOf("o"), escape)
	if m.pick != nil || strings.Contains(plain(m), "Open a link") {
		t.Error("Esc leaves the picker")
	}
	if _, cmd := updated(linked(&o, refs, keyOf("o")), escape); cmd != nil {
		t.Error("Esc in the picker closed the Station")
	}
}

func TestPickerTakesClicks(t *testing.T) {
	var o opened
	refs := relay.Refs{PRs: []string{prLink}, URLs: []string{urlLink}}
	m := linked(&o, refs, keyOf("o"))
	click := at(t, m, "app.datadoghq.eu")
	linked2(m, click)
	if !slices.Equal(o.links, []string{urlLink}) {
		t.Errorf("a click on the picker's row opened %v", o.links)
	}
	o = opened{}
	m = linked(&o, refs, keyOf("o"))
	m = linked2(m, tea.MouseClickMsg{Button: tea.MouseLeft, X: 5, Y: m.height - 3})
	if len(o.links) != 0 || m.pick != nil {
		t.Errorf("a click away from the picker: opened %v, picker %v", o.links, m.pick)
	}
}

func TestWithoutOpenLinksOnlyToggle(t *testing.T) {
	var m tea.Model = New(theme.Default(), func() time.Time { return now })
	m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 30})
	m, _ = m.Update(Loaded{Messages: []relay.Message{{ID: 1, From: "side-1", To: relay.TrackHandle, Kind: relay.Report,
		Body: "x\n" + long(8), At: now, Refs: relay.Refs{PRs: []string{prLink}}}}})
	mm := m.(Model)
	click := at(t, mm, "PR acme/api#12")
	mm = linked2(mm, click)
	if !mm.open[1] {
		t.Error("without an Open action, a click on a link doesn't toggle")
	}
	if strings.Contains(plain(mm), "o link") {
		t.Error("the o hint shows without an Open action")
	}
}

func TestOHintShowsForAMessageWithALink(t *testing.T) {
	var o opened
	if out := plain(linked(&o, relay.Refs{PRs: []string{prLink}})); !strings.Contains(out, "o link") {
		t.Errorf("no o hint:\n%s", out)
	}
	if out := plain(linked(&o, relay.Refs{Files: []string{"a.go"}})); strings.Contains(out, "o link") {
		t.Errorf("an o hint for a message without a link:\n%s", out)
	}
}

func TestAClickOnADecisionsLinkOpensIt(t *testing.T) {
	var o opened
	var m tea.Model = New(theme.Default(), func() time.Time { return now }).WithActions(Actions{Open: o.open})
	m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	m, _ = m.Update(withDecisions(merge(3)))
	click := at(t, m.(Model), "PR acme/api#283")
	click.X += 2
	next, cmd := m.Update(click)
	settle(next, cmd)
	if !slices.Equal(o.links, []string{"https://github.com/acme/api/pull/283"}) {
		t.Errorf("a click on the decision's PR opened %v", o.links)
	}
	click.X = 0
	next, cmd = m.Update(click)
	settle(next, cmd)
	if len(o.links) != 1 {
		t.Errorf("a click off the link opened %v", o.links)
	}
}

func TestTheOHintOnlyShowsWhileTheRelayHasTheKeys(t *testing.T) {
	var o opened
	refs := relay.Refs{PRs: []string{prLink}, URLs: []string{urlLink}}
	if out := plain(linked(&o, refs, keyOf("o"))); strings.Contains(out, "o link") {
		t.Errorf("the picker's hint row has the o hint:\n%s", out)
	}
	var m tea.Model = New(theme.Default(), func() time.Time { return now }).WithActions(Actions{Open: o.open})
	m, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	l := withDecisions(merge(3))
	l.Messages = append(slices.Clone(l.Messages), relay.Message{ID: 9, From: "side-1", To: relay.TrackHandle, Kind: relay.Report, Body: "x", At: now, Refs: refs})
	m, _ = m.Update(l)
	if !m.(Model).inbox.focused {
		t.Fatal("the inbox doesn't take the keys")
	}
	if out := plain(m.(Model)); strings.Contains(out, "o link") {
		t.Errorf("the inbox's hint row has the o hint:\n%s", out)
	}
	m, _ = m.Update(tab)
	if out := plain(m.(Model)); !strings.Contains(out, "o link") || !strings.Contains(out, "Tab decisions") {
		t.Errorf("the relay's hint row, beside a decision, lacks the o hint:\n%s", out)
	}
}

func TestThePickerKeepsTheRelayInAShortPopup(t *testing.T) {
	var o opened
	var links []string
	for i := range 12 {
		links = append(links, "https://example.com/"+strings.Repeat("a", i+1))
	}
	var m tea.Model = New(theme.Default(), func() time.Time { return now }).WithActions(Actions{Open: o.open})
	m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 14})
	m, _ = m.Update(withDecisions(merge(3)))
	l := withDecisions(merge(3))
	l.Messages = append(slices.Clone(l.Messages), relay.Message{ID: 9, From: "side-1", To: relay.TrackHandle, Kind: relay.Report, Body: "x", At: now, Refs: relay.Refs{URLs: links}})
	m, _ = m.Update(l)
	m, _ = m.Update(tab)
	m, _ = m.Update(keyOf("o"))
	out := osc.ReplaceAllString(plain(m.(Model)), "")
	if n := len(strings.Split(out, "\n")); n > 14 {
		t.Errorf("the popup is %d rows, in a 14 row terminal:\n%s", n, out)
	}
	if !strings.Contains(out, "Relay Station") || !strings.Contains(out, "Open a link") {
		t.Errorf("the relay or the picker is gone:\n%s", out)
	}
	for range 11 {
		m, _ = m.Update(down)
	}
	if out := osc.ReplaceAllString(plain(m.(Model)), ""); !strings.Contains(out, "example.com/aaaaaaaaaaaa") {
		t.Errorf("the last link doesn't scroll into view:\n%s", out)
	}
}
