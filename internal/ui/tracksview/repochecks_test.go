package tracksview

import (
	"context"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/internal/ui/source"
)

func TestAddingAndRemovingChecks(t *testing.T) {
	f := &fakeRepos{}
	_, _ = f.Add(context.Background(), source.Repository{Name: "shop", Path: "/src/shop", BaseBranch: "main"})
	m := reposTab(t, f)
	m = settle(m, tea.KeyPressMsg{Code: tea.KeyDown}, tea.KeyPressMsg{Code: tea.KeyEnter})
	if strings.Contains(plainView(m), "Remove check") {
		t.Fatal("a repo without checks shows a check")
	}

	m = press(t, m, "Add check")
	if m.repos.form.focus != checkField(0, checkName) {
		t.Fatalf("Add check: focus %d; want the first check's name", m.repos.form.focus)
	}
	m = typeText(m, "lint")
	m = settle(m, tea.KeyPressMsg{Code: tea.KeyTab})
	m = typeText(m, "pnpm lint")
	if !strings.Contains(plainView(m), "Check · lint") {
		t.Error("the check's frame should carry its name")
	}
	for m.repos.form.focus != fieldAddCheck {
		m = settle(m, tea.KeyPressMsg{Code: tea.KeyTab})
	}
	m = settle(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.repos.form.focus != checkField(1, checkName) {
		t.Fatalf("Add check again: focus %d; want the second check's name", m.repos.form.focus)
	}
	m = typeText(m, "test")
	m = settle(m, tea.KeyPressMsg{Code: tea.KeyTab})
	m = typeText(m, "pnpm test {args}")
	m = settle(m, tea.KeyPressMsg{Code: tea.KeyTab})
	if m.repos.form.focus != checkField(1, checkRemove) {
		t.Fatalf("focus %d; want the second check's Remove", m.repos.form.focus)
	}

	for m.repos.form.focus != fieldSave {
		m = settle(m, tea.KeyPressMsg{Code: tea.KeyTab})
	}
	m = settle(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	want := []source.Check{{Name: "lint", Command: "pnpm lint"}, {Name: "test", Command: "pnpm test {args}"}}
	if got := f.entries[0].Checks; !slices.Equal(got, want) {
		t.Fatalf("saved checks %+v; want %+v", got, want)
	}

	m = settle(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if strings.Contains(plainView(m), " Save ") {
		t.Error("an unchanged repo with checks counts as changed")
	}
	m, _ = m.pressField(checkField(0, checkRemove))
	if len(m.repos.form.checks) != 1 || m.repos.form.focus != checkField(0, checkName) || !m.repos.form.dirty() {
		t.Fatalf("removing the first check: %d left, focus %d; want test left, focused, and a change", len(m.repos.form.checks), m.repos.form.focus)
	}
}

func TestCheckErrorsFocusTheirField(t *testing.T) {
	f := &fakeRepos{}
	_, _ = f.Add(context.Background(), source.Repository{Name: "shop", Path: "/src/shop", BaseBranch: "main",
		Servers: []source.DevServer{{Name: "web", Command: "pnpm dev", PortMode: source.PortAssigned}},
		Checks:  []source.Check{{Name: "lint", Command: "pnpm lint"}, {Name: "test", Command: "pnpm test '{args}'"}}})
	m := reposTab(t, f)
	m = settle(m, tea.KeyPressMsg{Code: tea.KeyDown})
	if !m.repos.form.fieldError(&source.FieldError{Field: source.CheckField(1, "command"), Message: "{args} can't be inside quotes."}) {
		t.Fatal("a check field error wasn't taken")
	}
	if m.repos.form.focus != checkField(1, checkCommand) {
		t.Errorf("focus %d; want the second check's command", m.repos.form.focus)
	}
	if _, _, ok := checkField(0, checkName).server(); ok {
		t.Error("a check's field reads as a dev server's")
	}
}
