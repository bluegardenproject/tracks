package agents

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/bluegardenproject/tracks/internal/track"
)

// ErrNoRepos is returned for a work or review track without repos.
var ErrNoRepos = errors.New("track has no repos")

// ErrNoPromptFile is returned for a start with a first prompt and no
// file to pass it in.
var ErrNoPromptFile = errors.New("no file for the first prompt")

// Spec is what an engine needs to start on a track.
type Spec struct {
	Track track.Track
	// Program is the engine's CLI: a path, or a name on PATH.
	Program string
	// Auto is the engine's auto mode, from the Engines tab.
	Auto bool
	// Resume continues the track's session: the session brings back its
	// prompt and model, so neither is passed. The effort is: Claude's
	// --effort holds for one session only.
	Resume bool
	// DraftPRs names the track's repos that open pull requests as
	// drafts: for a side track, those whose pull requests stay drafts.
	DraftPRs []string
	// Side is set for a side track: it gets SideTrackContract, which
	// takes DraftPRs' place.
	Side *SideTrack
	// Setup says the track's repos have a setup for the agent to wait
	// for.
	Setup bool
	// DevServers says the track's repos have dev servers, which the
	// agent runs through tracks.
	DevServers bool
	// Checks are the checks of the track's repos the agent can run with
	// tracks check, in their order; none where its kind can't. The
	// prompt names them.
	Checks []RepoCheck
	// SocketDir is where the daemon listens, and BinDir goes first on
	// the pane's PATH.
	SocketDir, BinDir string
	// Hooks is the track's hooks, as the engine takes them: Claude's
	// settings file, Cursor's plugin folder; "" for none. MCPConfig is
	// Claude's file for Tracks' MCP server; Cursor's is in its plugin.
	Hooks, MCPConfig string
	// Token is the agent's token, exported in its pane; "" for none.
	Token string
	// PromptFile is where the first prompt is kept for the agent's
	// command to read, in the track's own folder; the caller writes
	// Start.Prompt to it. Not needed to resume.
	PromptFile string
}

// RepoCheck is one of a track's checks, as a prompt would name it.
type RepoCheck struct {
	Repo, Name string
	TakesArgs  bool
}

// Start is the command a track's agent pane runs, and the folder it
// starts in. A command that reads its first prompt from PromptFile has
// the prompt in Prompt: WritePrompt writes it, before the pane opens.
type Start struct{ Command, Dir, Prompt, PromptFile string }

// WritePrompt writes the first prompt to its file, readable by the user
// only. It does nothing for a start that has none.
func (s Start) WritePrompt() error {
	if s.PromptFile == "" {
		return nil
	}
	return WritePrompt(s.PromptFile, s.Prompt)
}

// WritePrompt writes a prompt to file for a command to read, in a folder
// made if need be; the file is the user's alone.
func WritePrompt(file, prompt string) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(file, []byte(prompt), 0o600); err != nil {
		return err
	}
	return os.Chmod(file, 0o600)
}

// Wrap puts line in the pane scaffolding for s's track.
func (s Spec) Wrap(line CommandLine) string {
	return Wrapper{TrackID: s.Track.ID, SocketDir: s.SocketDir, BinDir: s.BinDir, Token: s.Token}.Command(line)
}

// DocDir is the folder a doc track works in: the document itself when
// it is a folder, else the folder holding it. Empty for other kinds.
func DocDir(t track.Track) string {
	if t.Kind != track.Doc || t.Document == "" {
		return ""
	}
	if info, err := os.Stat(t.Document); err == nil && info.IsDir() {
		return t.Document
	}
	return filepath.Dir(t.Document)
}

// Home is the folder a pane opens in when a track has nothing better.
func Home() string {
	home, _ := os.UserHomeDir()
	return home
}
