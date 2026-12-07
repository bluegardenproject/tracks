package claude

import (
	"testing"

	"github.com/bluegardenproject/tracks/internal/golden"
)

func TestReviewerLine(t *testing.T) {
	got := string(ReviewerLine("claude", "opus", "/h/claude-settings.json", "/r/brief.md", "/r/prompt.md")) + "\n" +
		string(ReviewerLine("claude", "", "", "/r/brief.md", "/r/prompt.md")) + "\n"
	golden.Check(t, "testdata/reviewer-line.golden", got)
}
