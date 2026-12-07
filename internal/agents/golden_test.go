package agents_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/agents/claude"
	"github.com/bluegardenproject/tracks/internal/agents/cursor"
	"github.com/bluegardenproject/tracks/internal/golden"
	"github.com/bluegardenproject/tracks/internal/track"
)

// tempDir is where the golden files show a case's temporary folder.
const tempDir = "/tmp/track"

// TestCommandsMatchGolden keeps every start and resume command, prompts
// included, in testdata: a prompt changes only on purpose. A first prompt
// is in the file its command reads, so it's shown beside the command.
func TestCommandsMatchGolden(t *testing.T) {
	engines := []struct {
		name    string
		program string
		command func(agents.Spec) (agents.Start, error)
	}{
		{"claude", "claude", claude.Command},
		{"cursor", "agent", cursor.Command},
	}
	for _, e := range engines {
		for _, resume := range []bool{false, true} {
			var out strings.Builder
			for _, c := range spawnCases {
				tr := c.track(t)
				s := c.spec(tr, e.program)
				s.Resume = resume
				got, err := e.command(s)
				if err != nil {
					t.Fatalf("%s %s: %v", e.name, c.name, err)
				}
				text := fmt.Sprintf("=== %s\ndir: %s\n\n%s\n\n", c.name, got.Dir, got.Command)
				if got.Prompt != "" {
					text += fmt.Sprintf("prompt in %s:\n%s\n<<< end of prompt\n\n", got.PromptFile, got.Prompt)
				}
				if dir := caseDir(tr); dir != "" {
					text = strings.ReplaceAll(text, dir, tempDir)
				}
				if home, err := os.UserHomeDir(); err == nil && got.Dir == home {
					text = strings.Replace(text, "dir: "+home+"\n", "dir: ~\n", 1)
				}
				out.WriteString(text)
			}
			name := e.name
			if resume {
				name += "-resume"
			}
			golden.Check(t, filepath.Join("testdata", name+".golden"), out.String())
		}
	}
}

// caseDir is the temporary folder a case's repos and document are in.
func caseDir(t track.Track) string {
	switch {
	case len(t.Repos) > 0:
		return filepath.Dir(t.Repos[0].Path)
	case t.Document != "":
		return filepath.Dir(t.Document)
	}
	return ""
}
