package tracks

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/track"
)

// addGitHubRepo registers a repo called name, in a folder called folder
// with origin on GitHub as slug.
func addGitHubRepo(t *testing.T, f *fixture, name, folder, slug string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), folder)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "git@github.com:" + slug + ".git"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if _, err := f.store.AddRepo(context.Background(), store.Repo{Name: name, Path: dir, BaseBranch: "main"}); err != nil {
		t.Fatal(err)
	}
}

func TestCreateTakesAnyNameOfARepo(t *testing.T) {
	f := newFixture(t)
	addGitHubRepo(t, f, "Acme Payments", "payments-service", "acme/payments")
	for _, ref := range []string{"Acme Payments", "acme payments", "acme/payments", "ACME/Payments", "payments", "payments-service"} {
		got, err := f.svc.Create(context.Background(), Request{Kind: track.Work, Repos: []string{ref}, Prompt: "go"}, func(string) {})
		if err != nil || len(got.Track.Repos) != 1 || got.Track.Repos[0].Name != "Acme Payments" {
			t.Errorf("--repo %q: %+v, %v; want Acme Payments", ref, got.Track.Repos, err)
		}
	}
}

func TestCreateListsTheCandidatesOfAnAmbiguousRepo(t *testing.T) {
	f := newFixture(t)
	addGitHubRepo(t, f, "Acme Billing", "billing", "acme/billing")
	addGitHubRepo(t, f, "Other Billing", "billing-api", "other/billing")
	_, err := f.svc.Create(context.Background(), Request{Kind: track.Work, Repos: []string{"billing"}, Prompt: "go"}, func(string) {})
	if err == nil || !strings.Contains(err.Error(), "billing could be Acme Billing (acme/billing, ") ||
		!strings.Contains(err.Error(), " or Other Billing (other/billing, ") {
		t.Errorf("an ambiguous repo: %v; want both candidates listed", err)
	}
	_, err = f.svc.Create(context.Background(), Request{Kind: track.Work, Repos: []string{"nope"}, Prompt: "go"}, func(string) {})
	if want := "There's no repo nope on the Repositories tab. Repos: Acme Billing, api, Other Billing, web."; err == nil || err.Error() != want {
		t.Errorf("an unknown repo: %v; want %q", err, want)
	}
}

func TestCheckRepoTakesAnyNameOfATrackRepo(t *testing.T) {
	f := newFixture(t)
	addGitHubRepo(t, f, "Acme Payments", "payments-service", "acme/payments")
	got, err := f.svc.Create(context.Background(), Request{Kind: track.Work, Repos: []string{"api", "Acme Payments"}, Prompt: "go"}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	for ref, want := range map[string]string{
		"acme/payments": "Acme Payments", "payments-service": "Acme Payments", "API": "api",
		"web": "web", // not in the track: left for the check's own message
		"":    "",
	} {
		if r, err := f.svc.checkRepo(context.Background(), got.Track.ID, ref); err != nil || r != want {
			t.Errorf("checkRepo(%q) = %q, %v; want %q", ref, r, err, want)
		}
	}
}

func TestChecksInTakesAnyNameOfARepo(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	addGitHubRepo(t, f, "Acme Payments", "payments-service", "acme/payments")
	all, err := f.store.Repos(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range all {
		r.Checks = []store.Check{{Name: "lint", Command: "pnpm lint"}}
		if _, err := f.store.UpdateRepo(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	f.svc.Checkers = &fakeChecks{}
	got, err := f.svc.Create(ctx, Request{Kind: track.Work, Repos: []string{"api", "Acme Payments"}, Prompt: "go"}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	for ref, want := range map[string][]string{"": {"Acme Payments", "api"}, "acme/payments": {"Acme Payments"}, "payments-service": {"Acme Payments"}, "API": {"api"}} {
		checks, err := f.svc.ChecksIn(ctx, got.Track.ID, ref)
		var repos []string
		for _, c := range checks {
			repos = append(repos, c.Repo)
		}
		slices.Sort(repos)
		if err != nil || !slices.Equal(repos, want) {
			t.Errorf("ChecksIn(%q) = %v, %v; want checks of %v", ref, repos, err, want)
		}
	}
	if _, err := f.svc.ChecksIn(ctx, got.Track.ID, "web"); err == nil || err.Error() != "This track has no checks in a repo named web." {
		t.Errorf("a repo that isn't in the track: %v", err)
	}
}
