package agents

import (
	"strings"
	"testing"
)

func TestSideTrackContractTakeoverPR(t *testing.T) {
	s := SideTrack{
		Main:   "main-track",
		Handle: "side-123456",
		PR:     &SidePR{URL: "https://github.com/acme/api/pull/42", Branch: "feat/existing", Repo: "api"},
	}
	got := SideTrackContract(s, nil, 1)
	for _, want := range []string{
		"https://github.com/acme/api/pull/42",
		"`feat/existing`",
		"in api",
		"do not create a new branch or open a new pull request",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("SideTrackContract missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "gh pr create --draft") {
		t.Errorf("takeover side track contract should not ask for gh pr create --draft:\n%s", got)
	}
}
