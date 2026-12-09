package actions

import (
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/golden"
)

func TestSidePromptsMatchGolden(t *testing.T) {
	golden.Check(t, "testdata/side-conflicts.golden", SideConflicts("acme/api#231", "main"))
	golden.Check(t, "testdata/side-ci-failed.golden", SideCIFailed("acme/api#231", "0123abc", "lint, test"))
	for _, engine := range []string{"claude", "cursor"} {
		text, ok := SideThreads(engine, "acme/api#231", "https://github.com/acme/api/pull/231", 3, true, true)
		if !ok {
			t.Fatalf("no threads prompt for %s", engine)
		}
		golden.Check(t, "testdata/side-threads."+engine+".golden", text)
		own, _ := SideThreads(engine, "acme/api#231", "https://github.com/acme/api/pull/231", 3, false, true)
		golden.Check(t, "testdata/side-threads."+engine+".own-replies.golden", own)
		alone, _ := SideThreads(engine, "acme/api#231", "https://github.com/acme/api/pull/231", 3, false, false)
		golden.Check(t, "testdata/side-threads."+engine+".no-report.golden", alone)
		if !strings.HasPrefix(own, alone+" ") || strings.Contains(alone, "relay send") {
			t.Errorf("the %s prompt without a main track should be the one with a report, less its report: %q", engine, alone)
		}
	}
	if one, _ := SideThreads("claude", "acme/api#231", "https://github.com/acme/api/pull/231", 1, true, true); !strings.HasPrefix(one, "1 comment on your PR acme/api#231 waits for an answer.") {
		t.Errorf("one comment: %q", one)
	}
	if _, ok := SideThreads("codex", "acme/api#231", "https://github.com/acme/api/pull/231", 3, true, true); ok {
		t.Error("an engine without a prompt got one")
	}
	golden.Check(t, "testdata/side-restack.golden", SideRestack("acme/api#232", "relay-store", "main", "0123abc"))
	golden.Check(t, "testdata/ask-main.golden", AskMain("side-000123", "relay-cli", "3 review threads on PR acme/api#231 wait for an answer."))
}
