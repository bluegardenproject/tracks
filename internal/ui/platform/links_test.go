package platform

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/bluegardenproject/tracks/internal/theme"
)

var osc = regexp.MustCompile(`\x1b\]8;[^\x07\x1b]*(?:\x07|\x1b\\)`)

const (
	prURL      = "https://github.com/acme/api/pull/12"
	watchedURL = "https://github.com/acme/api/pull/42"
)

func linkedPlatform(t *testing.T, open func(string) error, msgs ...tea.Msg) tea.Model {
	t.Helper()
	return update(t, New(Config{Theme: theme.Default(), OpenURL: open}), append([]tea.Msg{size, loadedMsg{signals: Signals{
		PRs:      []PR{{Index: 1, PR: "PR #12", Action: "solve 3 comments", URL: prURL}},
		Watching: []WatchedPR{{PR: "acme/api#42", URL: watchedURL}},
	}}}, msgs...)...)
}

func plainRow(t *testing.T, m tea.Model, text string) (int, string) {
	t.Helper()
	for i, l := range m.(Model).layout().lines {
		if l = osc.ReplaceAllString(escapes.ReplaceAllString(l, ""), ""); strings.Contains(l, text) {
			return i, l
		}
	}
	t.Fatalf("%q not shown:\n%s", text, view(m))
	return 0, ""
}

func TestAClickOnAPRsNameOpensIt(t *testing.T) {
	var opened []string
	m := linkedPlatform(t, func(u string) error { opened = append(opened, u); return nil })
	for _, tc := range []struct{ text, want string }{{"PR #12", prURL}, {"acme/api#42", watchedURL}} {
		y, line := plainRow(t, m, tc.text)
		if !strings.Contains(line, tc.text+" ↗") {
			t.Errorf("%q has no arrow: %q", tc.text, line)
		}
		var did bool
		m, did = click(t, m, 3, y)
		if !did {
			t.Fatalf("a click on %q did nothing", tc.text)
		}
		if got := opened[len(opened)-1]; got != tc.want {
			t.Errorf("a click on %q opened %q, want %q", tc.text, got, tc.want)
		}
	}
	// The arrow is part of the link; the rest of the row and the
	// frame's border are not.
	y, line := plainRow(t, m, "PR #12")
	arrow := strings.Index(line, "↗")
	n := len(opened)
	if _, did := click(t, m, len([]rune(line[:arrow])), y); !did || len(opened) != n+1 {
		t.Error("a click on the arrow didn't open the PR")
	}
	for _, x := range []int{0, 1, 24, 25} {
		if _, did := click(t, m, x, y); did {
			t.Errorf("a click at x=%d, off the link, did something", x)
		}
	}
	if len(opened) != n+1 {
		t.Errorf("opened %v", opened)
	}
}

func TestThePRsButtonStillSolves(t *testing.T) {
	var solved []int
	var m tea.Model = New(Config{Theme: theme.Default(), OpenURL: func(string) error { return nil }, Solve: func(i int) error { solved = append(solved, i); return nil }})
	m = update(t, m, size, loadedMsg{signals: Signals{PRs: []PR{{Index: 1, PR: "PR #12", Action: "solve 3 comments", URL: prURL}}}})
	if _, did := click(t, m, 4, rowOf(t, m, "solve 3 comments")); !did || !slices.Equal(solved, []int{1}) {
		t.Errorf("solved %v", solved)
	}
}

func TestAPRIsAnUnderlinedHyperlink(t *testing.T) {
	m := linkedPlatform(t, nil)
	raw := strings.Join(m.(Model).layout().lines, "\n")
	for _, url := range []string{prURL, watchedURL} {
		if !strings.Contains(raw, "\x1b]8;;"+url) {
			t.Errorf("%s isn't a hyperlink", url)
		}
	}
	// A PR without a URL is a plain name, as before.
	m = update(t, New(Config{Theme: theme.Default(), OpenURL: func(string) error { return nil }}), size,
		loadedMsg{signals: Signals{PRs: []PR{{Index: 1, PR: "PR #12", Action: "solve 3 comments"}}}})
	if _, line := plainRow(t, m, "PR #12"); strings.Contains(line, "↗") {
		t.Errorf("a PR without a URL has an arrow: %q", line)
	}
	if _, did := click(t, m, 3, rowOf(t, m, "PR #12")); did {
		t.Error("a click on a PR without a URL did something")
	}
}

func TestAnOpenErrorShowsUnderSignals(t *testing.T) {
	m := linkedPlatform(t, func(string) error { return errors.New("open failed: no browser") })
	y, _ := plainRow(t, m, "PR #12")
	m, _ = click(t, m, 3, y)
	v := view(m)
	// The notice wraps in the narrow pane.
	if i := strings.Index(v, "Couldn't open the"); i < strings.Index(v, "Signals") || i < 0 || !strings.Contains(v, "browser") {
		t.Errorf("the error isn't shown under Signals:\n%s", v)
	}
	for _, l := range strings.Split(v, "\n") {
		if w := lipgloss.Width(l); w > 26 {
			t.Errorf("a line is %d wide: %q", w, l)
		}
	}
}

func TestALongPRNameIsCutBeforeItsArrow(t *testing.T) {
	m := update(t, New(Config{Theme: theme.Default(), OpenURL: func(string) error { return nil }}), size,
		loadedMsg{signals: Signals{Watching: []WatchedPR{{PR: "acme/very-long-repository-name#12345", URL: watchedURL}}}})
	_, line := plainRow(t, m, "acme/very")
	if !strings.Contains(line, "… ↗") || lipgloss.Width(line) > 26 {
		t.Errorf("the arrow is cut off or the row overflows: %q", line)
	}
}
