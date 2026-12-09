package actions

import (
	"fmt"
	"strings"

	"github.com/bluegardenproject/tracks/internal/mergeplan"
)

// The prompts Tracks types into a side track's agent as its main
// track's GitHub policies say (see docs/design/trains.md, "Side tracks
// and GitHub's events"), and into the main track's to ask the user.
// Each is Tracks' own words, with the user's authority, as a button's.

// SideConflicts has a side track bring its PR pr (owner/name#n) up to
// date with base, as update says, and solve the conflicts.
func SideConflicts(pr, base string, update mergeplan.Update) string {
	return fill("side-conflicts."+string(known(update)), "{pr}", pr, "{base}", base)
}

// SideCIFailed has a side track look into the checks that failed on
// its PR pr at commit head, and fix them or say why they aren't its.
func SideCIFailed(pr, head, checks string) string {
	return fill("side-ci-failed", "{pr}", pr, "{head}", head, "{checks}", checks)
}

// SideThreads has a track's agent on engine work through the n comments
// on its PR pr, at url, as the PR comments button does, ask as Prompt's.
// A side track reports to its main track once it's done: report says
// there's one; false for a track with no main track. False when engine
// has no prompt for that.
func SideThreads(engine, pr, url string, n int, ask, report bool, update mergeplan.Update) (string, bool) {
	work, ok := Prompt(engine, url, ask, update)
	if !ok {
		return "", false
	}
	comments, wait := fmt.Sprintf("%d comments", n), "wait"
	if n == 1 {
		comments, wait = "1 comment", "waits"
	}
	text := fill("side-threads", "{comments}", comments, "{pr}", pr, "{wait}", wait, "{work}", work)
	if report {
		text += " " + fill("side-threads-report", "{url}", url)
	}
	return text, true
}

// AskMain has a main track ask the user what its side track, handle
// side and named name, does about fact.
func AskMain(side, name, fact string) string {
	return fill("ask-main", "{side}", side, "{name}", name, "{fact}", fact)
}

func fill(prompt string, pairs ...string) string {
	b, err := prompts.ReadFile("prompts/" + prompt + ".txt")
	if err != nil {
		panic(err) // embedded: there
	}
	return strings.NewReplacer(pairs...).Replace(strings.TrimSpace(string(b)))
}

// SideRestack has a side track stacked on the PR pr of the track named
// name, merged into base at commit head, bring its branch up to date
// with base, as update says.
func SideRestack(pr, name, base, head string, update mergeplan.Update) string {
	return fill("side-restack."+string(known(update)), "{pr}", pr, "{name}", name, "{base}", base, "{head}", head)
}

// known is update, or UpdateCheck for one that's none of the three: the
// agent then reads the repo's merge methods itself.
func known(update mergeplan.Update) mergeplan.Update {
	switch update {
	case mergeplan.UpdateMerge, mergeplan.UpdateRebase:
		return update
	}
	return mergeplan.UpdateCheck
}
