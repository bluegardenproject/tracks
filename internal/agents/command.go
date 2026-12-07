package agents

import (
	"strings"

	"github.com/bluegardenproject/tracks/internal/shellx"
)

// The pane scaffolding and quoting are v1's (internal/agent). v1's exit
// sentinel file is a window option here.

// ExitOption is the window option the wrapper saves the agent's exit
// code in, for the daemon to find.
const ExitOption = "@tracks_exit"

// Wrapper is the shell scaffolding tracks puts around an agent command
// inside a tmux pane: the environment every track exports, and the
// login shell the pane falls back to so it stays usable afterwards.
//
// Shared rather than duplicated per provider because a difference here
// is not a wording difference — it is a track that never reports
// finishing, or a helper script that can't find its daemon.
type Wrapper struct {
	// TrackID is exported as TRACKS_ID so in-worktree helper scripts
	// can identify which track is calling. Every process in the pane
	// inherits it, whichever agent binary runs.
	TrackID string

	// SocketDir is exported as TRACKS_SOCKET_DIR so those same scripts
	// can find the daemon.
	SocketDir string

	// BinDir, when set, is prepended to PATH so a bare `tracks`
	// resolves even when the binary isn't on the login-shell PATH.
	BinDir string

	// Token, when set, is exported as TRACKS_AGENT_TOKEN: the agent's
	// identity for tracks mcp.
	Token string
}

// Command wraps an already-assembled agent command line — flags
// quoted, joined, provider's business — in that scaffolding, and
// returns the single string tmux should run in the new pane.
//
// tmux's `new-window <command>` hands its argument to /bin/sh -c, so
// this must produce a string rather than an argv.
func (w Wrapper) Command(line CommandLine) string {
	inner := string(line)
	// tmux keeps the code as long as the window lives, so a daemon that
	// was down when the agent exited still finds it.
	inner += "\ncode=$?\ntmux set-option -w -t \"$TMUX_PANE\" " + ExitOption + " \"$code\" 2>/dev/null"
	// The pane stays alive as a login shell once the agent exits, so
	// the user can keep working in the worktree.
	inner += "\nexec ${SHELL:-bash} -l"

	env := "TRACKS_ID=" + shellx.Quote(w.TrackID) +
		" TRACKS_SOCKET_DIR=" + shellx.Quote(w.SocketDir)
	if w.Token != "" {
		env += " " + TokenEnv + "=" + shellx.Quote(w.Token)
	}
	if w.BinDir != "" {
		// $PATH is expanded by the outer shell that runs this line.
		env += " PATH=" + shellx.Quote(w.BinDir) + `:"$PATH"`
	}

	// sh, not bash, for the outer wrapper: /bin/sh is the only shell
	// tmux relies on. The user's $SHELL is invoked only at the fallback
	// step above.
	return env + " sh -c " + shellx.Quote(inner)
}

// CommandLine is an agent command whose values have been quoted for
// /bin/sh. The type exists so Wrapper.Command cannot be handed a
// string that was assembled by concatenation — with two providers
// building their own flags, "remember to quote" is not a guarantee.
//
// Build one with Line.
type CommandLine string

// Line assembles an agent command: the binary, bare flags, and quoted
// values. Flags are emitted verbatim because they are literals in the
// source; everything that came from config, a track, or a user is
// quoted.
type Line struct {
	parts      []string
	promptFile string
}

// promptVar is the shell variable a command line reads its prompt into.
const promptVar = "tracks_prompt"

// NewLine starts a command line for the given binary.
func NewLine(binary string) *Line {
	return &Line{parts: []string{shellx.Quote(binary)}}
}

// Arg appends a positional argument.
func (l *Line) Arg(v string) *Line {
	l.parts = append(l.parts, shellx.Quote(v))
	return l
}

// PromptArg appends the prompt as a positional argument, read from file
// when the command runs. A prompt inline would count against tmux's
// limit on a pane's command, which a long task passes. The command
// reads the file whole, trailing newlines included, and doesn't start
// the agent when it can't. Call it once per line.
func (l *Line) PromptArg(file string) *Line {
	l.promptFile = file
	l.parts = append(l.parts, `"$`+promptVar+`"`)
	return l
}

// Flag appends a valueless flag, e.g. --force.
func (l *Line) Flag(name string) *Line {
	l.parts = append(l.parts, name)
	return l
}

// Set appends a flag and its value, e.g. --model gpt-5.3-codex.
func (l *Line) Set(name, value string) *Line {
	l.parts = append(l.parts, name, shellx.Quote(value))
	return l
}

// SetIf appends a flag and its value only when the value is non-empty.
// Every provider has flags that are omitted rather than passed empty —
// an empty --model would select a model named "".
func (l *Line) SetIf(name, value string) *Line {
	if value == "" {
		return l
	}
	return l.Set(name, value)
}

// Build returns the assembled command line.
func (l *Line) Build() CommandLine {
	cmd := strings.Join(l.parts, " ")
	if l.promptFile == "" {
		return CommandLine(cmd)
	}
	// printf x keeps the substitution from dropping the file's trailing
	// newlines.
	read := promptVar + "=$(cat " + shellx.Quote(l.promptFile) + " && printf x) && " +
		promptVar + "=${" + promptVar + "%x} && "
	return CommandLine(read + cmd)
}
