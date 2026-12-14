package supervisor

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func program(t *testing.T, script string) *exec.Cmd {
	t.Helper()
	dir := t.TempDir()
	cmd := exec.Command("/bin/sh", "-ec", script)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + dir, "XDG_CONFIG_HOME=" + dir, "XDG_STATE_HOME=" + dir}
	return cmd
}

func launch(t *testing.T, script string) *session {
	t.Helper()
	s, err := start(program(t, script))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.stop)
	return s
}

func screen(t *testing.T, s *session, want string) response {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		r := s.handle(request{Op: "snapshot"})
		if r.Error != "" {
			t.Fatal(r.Error)
		}
		if strings.Contains(r.Screen, want) {
			return r
		}
		if r.ExitCode != nil || time.Now().After(deadline) {
			t.Fatalf("want %q, got %+v", want, r)
		}
	}
}

func send(t *testing.T, s *session, req request) {
	t.Helper()
	if r := s.handle(req); r.Error != "" {
		t.Fatal(r.Error)
	}
}

func TestScreenAndTerminalReplies(t *testing.T) {
	s := launch(t, `
		stty raw -echo
		printf 'primary\033[?1049h\033[?25l\033[3;5H\033[6n'
		pos=$(dd bs=1 count=6 2>/dev/null)
		test "$pos" = "$(printf '\033[3;5R')"
		printf '\033[?2004h界'
		IFS= read -r pasted
		test "$pasted" = "$(printf '\033[200~héllo\033[201~')"
		printf '\033[?1049l\033[?25h pasted'
	`)
	r := screen(t, s, "界")
	if !r.Alternate || !r.CursorHidden || r.CursorX != 6 || r.CursorY != 2 || strings.Contains(r.Screen, "primary") {
		t.Fatalf("alternate screen: %+v", r)
	}
	send(t, s, request{Op: "paste", Text: "héllo"})
	send(t, s, request{Op: "input", Text: "\n"})
	r = screen(t, s, "primary pasted")
	if r.Alternate || r.CursorHidden || strings.Contains(r.Screen, "界") {
		t.Fatalf("restored screen: %+v", r)
	}
}

func TestResize(t *testing.T) {
	s := launch(t, `
		stty -echo
		stty size
		read -r line
		stty size
	`)
	screen(t, s, "24 80")
	for _, req := range []request{{Op: "resize", Cols: 80}, {Op: "resize", Cols: 513, Rows: 24}, {Op: "unknown"}} {
		if s.handle(req).Error == "" {
			t.Errorf("accepted %+v", req)
		}
	}
	send(t, s, request{Op: "resize", Cols: 105, Rows: 32})
	send(t, s, request{Op: "input", Text: "\n"})
	r := screen(t, s, "32 105")
	if r.Cols != 105 || r.Rows != 32 {
		t.Fatalf("emulator size %dx%d differs from PTY size", r.Cols, r.Rows)
	}
}

func TestDetachedOutputAndExit(t *testing.T) {
	s := launch(t, `
		i=0
		while [ "$i" -lt 4096 ]; do
			printf 'scrollback line %04d\n' "$i"
			i=$((i+1))
		done
		printf 'last output'
		exit 7
	`)
	select {
	case <-s.done:
	case <-time.After(10 * time.Second):
		t.Fatal("child stalled without a viewer")
	}
	r := screen(t, s, "last output")
	if r.ExitCode == nil || *r.ExitCode != 7 {
		t.Fatalf("missing nonzero exit: %+v", r)
	}
	if len(r.Scrollback) != historySize || r.Scrollback[0] != "scrollback line 3817" || r.Scrollback[historySize-1] != "scrollback line 4072" {
		t.Fatalf("expected last %d scrolled lines, got %v", historySize, r.Scrollback)
	}
	for _, op := range []string{"input", "paste", "resize"} {
		if s.handle(request{Op: op, Text: "late", Cols: 80, Rows: 24}).Error == "" {
			t.Errorf("accepted %s after exit", op)
		}
	}
}

func TestLargeInputWhileChildEchoes(t *testing.T) {
	for _, op := range []string{"input", "paste"} {
		t.Run(op, func(t *testing.T) {
			s := launch(t, "stty raw -echo; printf ready; exec /bin/cat")
			screen(t, s, "ready")
			text := strings.Repeat("echo this back\r\n", 3500) + "last line"
			send(t, s, request{Op: op, Text: text})
			screen(t, s, "last line")
			send(t, s, request{Op: "input", Text: " still alive"})
			screen(t, s, "last line still alive")
		})
	}
}

func TestExitWithInheritedSlave(t *testing.T) {
	// The descendant keeps the slave open until the test closes its pipe.
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	cmd := program(t, `trap '' HUP; read -r line <&3 & printf finished`)
	cmd.ExtraFiles = []*os.File{r}
	s, err := start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.stop)
	select {
	case <-s.done:
	case <-time.After(4 * time.Second):
		t.Fatal("waited indefinitely for the inherited slave")
	}
	if r := screen(t, s, "finished"); r.ExitCode == nil || *r.ExitCode != 0 {
		t.Fatalf("expected clean exit: %+v", r)
	}
}

func TestTerminalReplyDuringExit(t *testing.T) {
	s := launch(t, `stty raw -echo; printf 'finished\033[6n'`)
	<-s.done
	if r := screen(t, s, "finished"); r.ExitCode == nil || *r.ExitCode != 0 {
		t.Fatalf("terminal reply obscured exit: %+v", r)
	}
}

func TestStopEndsGroup(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	cmd := program(t, `trap '' HUP; sleep 10 >&3 & printf ready; wait`)
	cmd.ExtraFiles = []*os.File{w}
	s, err := start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.stop)
	w.Close()
	screen(t, s, "ready")
	s.stop()
	if err := r.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("descendant still holds pipe: %v", err)
	}
}

func TestFailedStart(t *testing.T) {
	var ready bytes.Buffer
	cmd := exec.Command(t.TempDir() + "/missing")
	if err := Run(t.Context(), &ready, cmd); err == nil || ready.Len() != 0 {
		t.Fatalf("missing program: %v, announced %q", err, ready.String())
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	cmd = program(t, "exit 0")
	if err := Run(ctx, io.Discard, cmd); err != context.Canceled || cmd.Process != nil {
		t.Fatalf("cancelled before start: %v, process %v", err, cmd.Process)
	}
}

func TestStopReapsChild(t *testing.T) {
	s := launch(t, "printf ready; read -r line")
	screen(t, s, "ready")
	s.stop()
	if s.cmd.ProcessState == nil || s.cmd.ProcessState.Success() {
		t.Fatalf("child not stopped: %v", s.cmd.ProcessState)
	}
	if _, err := s.master.Stat(); err == nil {
		t.Fatal("master still open")
	}
}
