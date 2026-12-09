package actions

import (
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/golden"
	"github.com/bluegardenproject/tracks/internal/mergeplan"
)

func TestSideUpdatePrompts(t *testing.T) {
	merge := SideConflicts("acme/api#231", "main", mergeplan.UpdateMerge)
	for _, want := range []string{"git fetch origin main", "git merge origin/main", "plain `git push`"} {
		if !strings.Contains(merge, want) {
			t.Errorf("conflicts in merge mode lack %q: %q", want, merge)
		}
	}
	if strings.Contains(merge, "--force-with-lease") || strings.Contains(merge, "Rebase onto") {
		t.Errorf("conflicts in merge mode rebase: %q", merge)
	}
	if rebase := SideConflicts("acme/api#231", "main", mergeplan.UpdateRebase); !strings.Contains(rebase, "Rebase onto main,") {
		t.Errorf("conflicts in rebase mode changed: %q", rebase)
	}
	restack := SideRestack("acme/api#232", "relay-store", "main", "0123abc", mergeplan.UpdateMerge)
	for _, want := range []string{"merge `origin/main`", "plain `git push`", "gh pr edit --base main"} {
		if !strings.Contains(restack, want) {
			t.Errorf("restack in merge mode lacks %q: %q", want, restack)
		}
	}
	if strings.Contains(restack, "rebase --onto") || strings.Contains(restack, "--force-with-lease") {
		t.Errorf("restack in merge mode rebases: %q", restack)
	}
	rebased := SideRestack("acme/api#232", "relay-store", "main", "0123abc", mergeplan.UpdateRebase)
	if !strings.Contains(rebased, "git rebase --onto origin/main 0123abc") {
		t.Errorf("restack in rebase mode changed: %q", rebased)
	}
	// A rebase leaves the force-push to the main track, with the command
	// to run: the side track's own is refused by its permission gate.
	for _, text := range []string{
		SideConflicts("acme/api#231", "main", mergeplan.UpdateRebase),
		rebased,
		SideConflicts("acme/api#231", "main", mergeplan.UpdateCheck),
		SideRestack("acme/api#232", "relay-store", "main", "0123abc", mergeplan.UpdateCheck),
	} {
		for _, want := range []string{"don't push yourself", `"rebased, needs force-push"`, "`git push --force-with-lease origin <your branch>`", "--to track --kind report"} {
			if !strings.Contains(text, want) {
				t.Errorf("a rebase doesn't hand the force-push over (%q): %q", want, text)
			}
		}
	}
	for _, text := range []string{
		SideConflicts("acme/api#231", "main", mergeplan.UpdateCheck),
		SideRestack("acme/api#232", "relay-store", "main", "0123abc", mergeplan.UpdateCheck),
	} {
		if !strings.Contains(text, checkCommand) {
			t.Errorf("unknown mode doesn't have the agent check the repo: %q", text)
		}
	}
}

func TestSidePromptsMatchGolden(t *testing.T) {
	for _, update := range updates {
		golden.Check(t, "testdata/side-conflicts."+string(update)+".golden", SideConflicts("acme/api#231", "main", update))
		golden.Check(t, "testdata/side-restack."+string(update)+".golden", SideRestack("acme/api#232", "relay-store", "main", "0123abc", update))
	}
	golden.Check(t, "testdata/side-ci-failed.golden", SideCIFailed("acme/api#231", "0123abc", "lint, test"))
	const merge = mergeplan.UpdateMerge
	for _, engine := range []string{"claude", "cursor"} {
		text, ok := SideThreads(engine, "acme/api#231", "https://github.com/acme/api/pull/231", 3, true, true, merge)
		if !ok {
			t.Fatalf("no threads prompt for %s", engine)
		}
		golden.Check(t, "testdata/side-threads."+engine+".golden", text)
		own, _ := SideThreads(engine, "acme/api#231", "https://github.com/acme/api/pull/231", 3, false, true, merge)
		golden.Check(t, "testdata/side-threads."+engine+".own-replies.golden", own)
		alone, _ := SideThreads(engine, "acme/api#231", "https://github.com/acme/api/pull/231", 3, false, false, merge)
		golden.Check(t, "testdata/side-threads."+engine+".no-report.golden", alone)
		if !strings.HasPrefix(own, alone+" ") || strings.Contains(alone, "relay send") {
			t.Errorf("the %s prompt without a main track should be the one with a report, less its report: %q", engine, alone)
		}
	}
	if one, _ := SideThreads("claude", "acme/api#231", "https://github.com/acme/api/pull/231", 1, true, true, merge); !strings.HasPrefix(one, "1 comment on your PR acme/api#231 waits for an answer.") {
		t.Errorf("one comment: %q", one)
	}
	if _, ok := SideThreads("codex", "acme/api#231", "https://github.com/acme/api/pull/231", 3, true, true, merge); ok {
		t.Error("an engine without a prompt got one")
	}
	golden.Check(t, "testdata/ask-main.golden", AskMain("side-000123", "relay-cli", "3 review threads on PR acme/api#231 wait for an answer."))
}

func TestAnUnknownModeChecks(t *testing.T) {
	if got, want := SideConflicts("acme/api#231", "main", ""), SideConflicts("acme/api#231", "main", mergeplan.UpdateCheck); got != want {
		t.Errorf("conflicts with no mode: %q", got)
	}
	if got, want := SideRestack("acme/api#232", "relay-store", "main", "0123abc", "x"), SideRestack("acme/api#232", "relay-store", "main", "0123abc", mergeplan.UpdateCheck); got != want {
		t.Errorf("restack with a bad mode: %q", got)
	}
	if got, _ := Prompt("claude", "https://github.com/acme/api/pull/23", true, ""); !strings.Contains(got, checkCommand) {
		t.Errorf("comments with no mode: %q", got)
	}
}
