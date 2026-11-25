package platform

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"

	"charm.land/lipgloss/v2"
	"github.com/bluegardenproject/tracks/internal/termtext"
	"github.com/bluegardenproject/tracks/internal/theme"
	"github.com/bluegardenproject/tracks/internal/ui/widget"
)

// grandCentral is Grand Central's title and inside: each side track and
// its badges, "empty" for none, and the notice of a click on one. A
// side track shows its Main Track instead, with a button back to it.
func (m Model) grandCentral() (string, []block, []string) {
	inner := m.width - 4
	if m.err != nil {
		return "Grand Central", []block{{lines: m.muted("Couldn't read the Platform: "+m.err.Error(), inner)}}, nil
	}
	var notice []string
	if m.notice != "" && m.noticeFor == targetSide {
		notice = m.muted(m.notice, inner)
	}
	if i := slices.IndexFunc(m.sides, func(s Side) bool { return s.Main }); i >= 0 {
		// A side track's way back: its main track's name, and a button.
		b := widget.NewButton("Back to main track", widget.ButtonDefault)
		return "Main Track", []block{{
			lines: []string{m.item(cutTo(m.sides[i].Name, inner)), " " + b.View(m.palette)},
			items: []item{{row: 0, kind: targetSide, index: i, whole: true}, {row: 1, width: b.Width(), kind: targetSide, index: i}},
		}}, notice
	}
	var blocks []block
	for i, s := range m.sides {
		// Its rows, name and badges, switch to its window.
		bl := block{lines: []string{m.item(cutTo(s.Name, inner))}}
		badges := widget.Badge(m.palette, s.Status)
		pr := ""
		if s.PR.Label != "" {
			pr = widget.Badge(m.palette, s.PR)
		}
		if pr != "" && s.Status.Label != "" && lipgloss.Width(badges+" "+pr) < inner {
			badges, pr = badges+" "+pr, ""
		}
		// A long status, "action required", leaves the PR's badge a row
		// of its own rather than cut.
		for _, row := range []string{badges, pr} {
			if row != "" {
				bl.lines = append(bl.lines, " "+row)
			}
		}
		for row := range bl.lines {
			bl.items = append(bl.items, item{row: row, kind: targetSide, index: i, whole: true})
		}
		blocks = append(blocks, bl)
	}
	if len(m.sides) == 0 {
		blocks = []block{{lines: []string{m.mutedText("empty")}}}
	}
	return "Grand Central", blocks, notice
}

// trainsBody is the Trains frame's inside: each train, its badges and
// its Collect messages, "empty" for none, and the notice of a Collect.
func (m Model) trainsBody() ([]block, []string) {
	inner := m.width - 4
	if m.err != nil {
		// Grand Central says why.
		return nil, nil
	}
	var blocks []block
	for i, t := range m.trains {
		// Its rows, name and badges, open its overlay, from border to
		// border.
		badges := widget.Badge(m.palette, t.Status)
		if t.Outcome.Label != "" {
			badges += " " + widget.Badge(m.palette, t.Outcome)
		}
		bl := block{
			lines: []string{m.item(cutTo(cmp.Or(t.Label, t.Handle), inner)), " " + badges},
			items: []item{{row: 0, kind: targetTrain, index: i, whole: true}, {row: 1, kind: targetTrain, index: i, whole: true}},
		}
		if t.Held {
			b := widget.NewButton("Collect messages", widget.ButtonAccent)
			bl.items = append(bl.items, item{row: len(bl.lines), width: b.Width(), kind: targetCollect})
			bl.lines = append(bl.lines, " "+b.View(m.palette))
		}
		blocks = append(blocks, bl)
	}
	if len(m.trains) == 0 {
		blocks = []block{{lines: []string{m.mutedText("empty")}}}
	}
	var notice []string
	if m.notice != "" && m.noticeFor == targetCollect {
		notice = m.muted(m.notice, inner)
	}
	return blocks, notice
}

// signalsBody is the Signals frame's inside: the open decisions, each
// opening the Relay Station; the Relay Station and its count of new
// messages; each PR with open comments and its button; and the notice of
// a click on them.
func (m Model) signalsBody() ([]block, []string) {
	inner := m.width - 4
	var decisions []block
	for _, d := range m.signals.Decisions {
		head := m.attentionText(fmt.Sprintf("Decide #%d", d.Number))
		line := head + m.mutedText(" · "+cutTo(d.Question, max(1, inner-lipgloss.Width(head)-4)))
		decisions = append(decisions, block{lines: []string{line},
			items: []item{{row: 0, width: lipgloss.Width(line), kind: targetRelayStation, from: 2}}})
	}
	line := m.item("Relay Station")
	switch n := m.signals.RelayNew; {
	case n > 99:
		line += m.mutedText(" · ") + m.attentionText("99+")
	case n > 0:
		line += m.mutedText(" · ") + m.attentionText(strconv.Itoa(n)+" new")
	}
	// The whole line opens it, from the body's first column.
	station := block{lines: []string{line}, items: []item{{row: 0, width: lipgloss.Width(line), kind: targetRelayStation, from: 2}}}
	if m.signals.Held {
		b := widget.NewButton("Collect messages", widget.ButtonAccent)
		station.items = append(station.items, item{row: len(station.lines), width: b.Width(), kind: targetCollectSignals})
		station.lines = append(station.lines, " "+b.View(m.palette))
	}
	if len(m.signals.PRs) > 0 || len(m.signals.Watching) > 0 {
		station.lines = append(station.lines, "") // sets the PRs apart
	}
	blocks := append(decisions, station)
	for i, pr := range m.signals.PRs {
		name, w := m.prLink(pr.PR, pr.URL, inner)
		bl := block{lines: []string{name}}
		if pr.URL != "" {
			bl.items = append(bl.items, item{row: 0, from: 2, width: w, kind: targetOpenPR, index: i})
		}
		if pr.Sent {
			bl.lines = append(bl.lines, " "+m.mutedText(cutTo(pr.Action, inner-1)))
		} else {
			b := widget.NewButton(cutTo(pr.Action, inner-3), widget.ButtonDefault)
			bl.items = append(bl.items, item{row: 1, width: b.Width(), kind: targetSolve, index: pr.Index})
			bl.lines = append(bl.lines, " "+b.View(m.palette))
		}
		blocks = append(blocks, bl)
	}
	for i, wp := range m.signals.Watching {
		label, w := m.prLink(wp.PR, wp.URL, inner)
		watch := m.mutedText("watching")
		bl := block{}
		if wp.URL != "" {
			bl.items = []item{{row: 0, from: 2, width: w, kind: targetOpenWatching, index: i}}
		}
		if w+3+lipgloss.Width(watch) <= inner {
			bl.lines = []string{label + m.mutedText(" · ") + watch}
		} else {
			bl.lines = []string{label, " " + watch}
		}
		blocks = append(blocks, bl)
	}
	var notice []string
	if m.notice != "" && (m.noticeFor == targetCollectSignals || m.noticeFor == targetRelayStation || m.noticeFor == targetSolve ||
		m.noticeFor == targetOpenPR || m.noticeFor == targetOpenWatching) {
		notice = m.muted(m.notice, inner)
	}
	return blocks, notice
}

// prLink is a PR's name as a line of Signals, and its width: a link,
// underlined, with a trailing arrow, when the PR has a URL, so it reads
// as something to click; the name alone when it hasn't.
func (m Model) prLink(name, url string, inner int) (string, int) {
	if url == "" {
		text := cutTo(name, inner)
		return m.item(text), lipgloss.Width(text)
	}
	const arrow = " ↗"
	text := cutTo(name, max(1, inner-lipgloss.Width(arrow)))
	link := lipgloss.NewStyle().Foreground(m.palette.Color(theme.TextAccent)).Underline(true).Hyperlink(termtext.SingleLine(url)).Render(text)
	return link + lipgloss.NewStyle().Foreground(m.palette.Color(theme.TextAccent)).Render(arrow), lipgloss.Width(text) + lipgloss.Width(arrow)
}

// linkOf is the URL of the PR a click target of kind and index opens,
// "" for none.
func (m Model) linkOf(kind, index int) string {
	switch {
	case kind == targetOpenPR && index < len(m.signals.PRs):
		return m.signals.PRs[index].URL
	case kind == targetOpenWatching && index < len(m.signals.Watching):
		return m.signals.Watching[index].URL
	}
	return ""
}
