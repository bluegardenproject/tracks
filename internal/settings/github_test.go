package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitHubPolicy(t *testing.T) {
	var none GitHub
	for event, want := range map[string]Policy{EventConflicts: PolicyAuto, EventCIFailed: PolicyAuto, EventReviewThreads: PolicyAuto, "merged": PolicyMain} {
		if got := none.Policy(event); got != want {
			t.Errorf("default for %s = %q, want %q", event, got, want)
		}
	}
	set := GitHub{Conflicts: PolicyAsk, CIFailed: "sometimes", ReviewThreads: PolicyMain}
	for event, want := range map[string]Policy{EventConflicts: PolicyAsk, EventCIFailed: PolicyAuto, EventReviewThreads: PolicyMain} {
		if got := set.Policy(event); got != want {
			t.Errorf("%s set = %q, want %q: an unknown value is the default", event, got, want)
		}
	}

	path := filepath.Join(t.TempDir(), "settings.yaml")
	if err := Save(path, Settings{GitHub: GitHub{ReviewThreads: PolicyAsk}}); err != nil {
		t.Fatal(err)
	}
	s, err := Load(path)
	if err != nil || s.GitHub.Policy(EventReviewThreads) != PolicyAsk || s.GitHub.Policy(EventConflicts) != PolicyAuto {
		t.Errorf("loaded %+v, %v", s.GitHub, err)
	}
}

func TestGitHubAsksBeforeHumanReplies(t *testing.T) {
	on, off := true, false
	for _, c := range []struct {
		set  *bool
		want bool
	}{{nil, false}, {&on, true}, {&off, false}} {
		if got := (GitHub{AskBeforeHumanReplies: c.set}).AsksBeforeHumanReplies(); got != c.want {
			t.Errorf("set %v: asks %v, want %v", c.set, got, c.want)
		}
	}

	path := filepath.Join(t.TempDir(), "settings.yaml")
	if err := Save(path, Settings{GitHub: GitHub{AskBeforeHumanReplies: &on}}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(b), "ask_before_human_replies: true") {
		t.Errorf("settings.yaml reads %q, %v", b, err)
	}
	s, err := Load(path)
	if err != nil || !s.GitHub.AsksBeforeHumanReplies() {
		t.Errorf("loaded %+v, %v: want on", s.GitHub, err)
	}
	// A file saved before the default changed keeps what it says.
	if err := os.WriteFile(path, []byte("github:\n  ask_before_human_replies: false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if s, err := Load(path); err != nil || s.GitHub.AsksBeforeHumanReplies() {
		t.Errorf("loaded %+v, %v: want off", s.GitHub, err)
	}
}

func TestGitHubEndsOnMerge(t *testing.T) {
	on, off := true, false
	for _, c := range []struct {
		set  *bool
		want bool
	}{{nil, true}, {&on, true}, {&off, false}} {
		if got := (GitHub{EndOnMerge: c.set}).EndsOnMerge(); got != c.want {
			t.Errorf("set %v: ends %v, want %v", c.set, got, c.want)
		}
	}
	path := filepath.Join(t.TempDir(), "settings.yaml")
	if err := Save(path, Settings{GitHub: GitHub{EndOnMerge: &off}}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(b), "end_on_merge: false") {
		t.Errorf("settings.yaml reads %q, %v", b, err)
	}
	s, err := Load(path)
	if err != nil || s.GitHub.EndsOnMerge() {
		t.Errorf("loaded %+v, %v: want off", s.GitHub, err)
	}
}

func TestGitHubMergesPlans(t *testing.T) {
	if (GitHub{}).MergesPlans() {
		t.Fatal("default should be off")
	}
	if !(GitHub{MergePlans: true}).MergesPlans() {
		t.Fatal("true should be on")
	}
	path := filepath.Join(t.TempDir(), "settings.yaml")
	if err := Save(path, Settings{GitHub: GitHub{MergePlans: true}}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(b), "merge_plans: true") {
		t.Errorf("settings.yaml reads %q, %v", b, err)
	}
	s, err := Load(path)
	if err != nil || !s.GitHub.MergesPlans() {
		t.Errorf("loaded %+v, %v: want on", s.GitHub, err)
	}
}

func TestGitHubIgnoreCommenters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.yaml")
	if err := Save(path, Settings{GitHub: GitHub{IgnoreCommenters: []string{"acme-preview", "acme-*"}}}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(b), "ignore_commenters:") {
		t.Errorf("settings.yaml reads %q, %v", b, err)
	}
	s, err := Load(path)
	if err != nil || len(s.GitHub.IgnoreCommenters) != 2 || s.GitHub.IgnoreCommenters[1] != "acme-*" {
		t.Errorf("loaded %+v, %v", s.GitHub, err)
	}
}
