package agents_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/agents/claude"
	"github.com/bluegardenproject/tracks/internal/agents/cursor"
	"github.com/bluegardenproject/tracks/internal/track"
)

// offTmux is the test's environment with extra added, cut off from any
// tmux server: the start command's wrapper saves the agent's exit code
// in "$TMUX_PANE"'s window, and run from a track's pane that would mark
// the track's own agent as exited. TMUX and TMUX_PANE go, and a tmux
// that does nothing comes first in PATH.
func offTmux(t *testing.T, extra ...string) []string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tmux"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	var env []string
	for _, kv := range os.Environ() {
		switch {
		case strings.HasPrefix(kv, "TMUX="), strings.HasPrefix(kv, "TMUX_PANE="):
		case strings.HasPrefix(kv, "PATH="):
			env = append(env, "PATH="+dir+string(os.PathListSeparator)+strings.TrimPrefix(kv, "PATH="))
		default:
			env = append(env, kv)
		}
	}
	return append(env, extra...)
}

// echoArg is a program that writes its first argument, exactly, to out.
func echoArg(t *testing.T) (program, out string) {
	t.Helper()
	dir := t.TempDir()
	program, out = filepath.Join(dir, "fake"), filepath.Join(dir, "arg")
	script := "#!/bin/sh\nprintf %s \"$1\" > " + out + "\n"
	if err := os.WriteFile(program, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return program, out
}

func TestPromptArgPassesTheFileWhole(t *testing.T) {
	for _, prompt := range []string{
		"plain",
		"ends in newlines\n\n\n",
		"it's \"quoted\" $HOME `date` $(date) \\ * ; | & <>\n  indented\n",
		"  leading and trailing space \t",
		"ends in an x: x",
		strings.Repeat("a long line ", 5000),
	} {
		program, out := echoArg(t)
		file := filepath.Join(t.TempDir(), "p r'o\"mpt.md")
		if err := agents.WritePrompt(file, prompt); err != nil {
			t.Fatal(err)
		}
		line := agents.NewLine(program)
		line.PromptArg(file).Set("--model", "opus")
		if out, err := exec.Command("sh", "-c", string(line.Build())).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		got, err := os.ReadFile(out)
		if err != nil || string(got) != prompt {
			t.Errorf("the agent got %.40q (%d bytes), %v; want %.40q (%d bytes)", got, len(got), err, prompt, len(prompt))
		}
	}
}

func TestPromptArgWithoutItsFileStartsNothing(t *testing.T) {
	program, out := echoArg(t)
	line := agents.NewLine(program)
	line.PromptArg(filepath.Join(t.TempDir(), "gone.md"))
	if err := exec.Command("sh", "-c", string(line.Build())).Run(); err == nil {
		t.Error("the command succeeded without its prompt file")
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("the agent started without its prompt")
	}
}

func TestWritePromptIsPrivate(t *testing.T) {
	file := filepath.Join(t.TempDir(), "sub", "prompt.md")
	if err := agents.WritePrompt(file, "old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(file, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := agents.WritePrompt(file, "new"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(file)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("prompt file %v, %v; want 0600", info, err)
	}
	if dir, err := os.Stat(filepath.Dir(file)); err != nil || dir.Mode().Perm() != 0o700 {
		t.Errorf("prompt folder %v, %v; want 0700", dir, err)
	}
}

// A long task stays out of the command, which tmux refuses past about
// 16 KB, and reaches the agent as it was.
func TestLongTaskKeepsTheCommandShort(t *testing.T) {
	task := strings.Repeat("A task line with 'quotes', \"more\" and $dollars.\n", 400)
	for _, e := range []struct {
		name    string
		command func(agents.Spec) (agents.Start, error)
	}{{"claude", claude.Command}, {"cursor", cursor.Command}} {
		for _, kind := range []track.Kind{track.Work, track.Review, track.Ask} {
			c := spawnCase{kind: kind, repos: 1, auto: true}
			tr := c.track(t)
			tr.Prompt = task
			program, out := echoArg(t)
			s := c.spec(tr, program)
			s.PromptFile = filepath.Join(t.TempDir(), "prompt.md")
			start, err := e.command(s)
			if err != nil {
				t.Fatalf("%s %s: %v", e.name, kind, err)
			}
			if len(start.Command) > 2000 || strings.Contains(start.Command, "A task line") {
				t.Errorf("%s %s: the command is %d bytes and holds the task", e.name, kind, len(start.Command))
			}
			if !strings.Contains(start.Prompt, task) || len(start.Prompt) < len(task) {
				t.Errorf("%s %s: the prompt lost the task", e.name, kind)
			}
			if err := start.WritePrompt(); err != nil {
				t.Fatal(err)
			}
			if saved, err := os.ReadFile(s.PromptFile); err != nil || string(saved) != start.Prompt {
				t.Errorf("%s %s: the file holds %d bytes, %v; want the prompt", e.name, kind, len(saved), err)
			}
			cmd := exec.Command("sh", "-c", start.Command)
			cmd.Env = offTmux(t, "SHELL=/usr/bin/true")
			cmd.Dir = t.TempDir()
			if outb, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%s %s: %v: %s", e.name, kind, err, outb)
			}
			if got, _ := os.ReadFile(out); string(got) != start.Prompt {
				t.Errorf("%s %s: the agent got %d bytes, want the prompt's %d", e.name, kind, len(got), len(start.Prompt))
			}
		}
	}
}

func TestStartWithoutAPromptFile(t *testing.T) {
	c := spawnCase{kind: track.Ask, repos: 1}
	tr := c.track(t)
	s := c.spec(tr, "claude")
	s.PromptFile = ""
	if _, err := claude.Command(s); err != agents.ErrNoPromptFile {
		t.Errorf("claude: %v", err)
	}
	if _, err := cursor.Command(s); err != agents.ErrNoPromptFile {
		t.Errorf("cursor: %v", err)
	}
	s.Resume = true
	if start, err := claude.Command(s); err != nil || start.Prompt != "" || start.PromptFile != "" {
		t.Errorf("resuming claude: %+v, %v; want no prompt", start, err)
	}
	if start, err := cursor.Command(s); err != nil || start.Prompt != "" || start.PromptFile != "" {
		t.Errorf("resuming cursor: %+v, %v; want no prompt", start, err)
	}
}
