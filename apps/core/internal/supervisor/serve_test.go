package supervisor

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStatusWithoutProcessState(t *testing.T) {
	s := &session{failure: errors.New("wait failed"), closed: true}
	if r := s.handle(request{Op: "status"}); r.Error != "wait failed" || r.ExitCode != nil {
		t.Fatalf("failed wait reported as running: %+v", r)
	}
}

func TestPrivateSocketLifecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	r, w := io.Pipe()
	defer r.Close()
	done := make(chan error, 1)
	trigger, resume, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer trigger.Close()
	defer resume.Close()
	ack, notify, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer ack.Close()
	defer notify.Close()
	cmd := program(t, `
		stty raw -echo
		printf 'ready %s' "$$"
		read -r go <&3
		printf '\033[?1049haway %s\033[2;3H\033[6n' "$$"
		test "$(dd bs=1 count=6 2>/dev/null)" = "$(printf '\033[2;3R')"
		printf x >&4
		read -r line
		printf '\033[?1049l\r\nreceived %s on %s' "$line" "$$"
	`)
	cmd.ExtraFiles = []*os.File{trigger, notify}
	go func() {
		err := Run(ctx, w, cmd)
		w.CloseWithError(err)
		done <- err
	}()
	path, err := bufio.NewReader(r).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	path = strings.TrimSpace(path)
	dir := filepath.Dir(path)
	if info, err := os.Stat(dir); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("expected private socket directory: %v, %v", info, err)
	}
	connect := func() net.Conn {
		t.Helper()
		conn, err := net.DialTimeout("unix", path, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		conn.SetDeadline(time.Now().Add(2 * time.Second))
		return conn
	}
	visit := func(line string) response {
		t.Helper()
		conn := connect()
		defer conn.Close()
		if _, err := io.WriteString(conn, line+"\n"); err != nil {
			t.Fatal(err)
		}
		var reply response
		if err := json.NewDecoder(conn).Decode(&reply); err != nil {
			t.Fatal(err)
		}
		return reply
	}
	if r := visit(`bad json`); r.Error == "" {
		t.Fatal("accepted malformed request")
	}
	pid := fmt.Sprint(cmd.Process.Pid)
	for {
		r := visit(`{"op":"snapshot"}`)
		if strings.Contains(r.Screen, "ready "+pid) {
			break
		}
		if r.Error != "" || r.ExitCode != nil || ctx.Err() != nil {
			t.Fatalf("waiting for child: %+v", r)
		}
		time.Sleep(10 * time.Millisecond)
	}
	// No viewer is connected between triggering the screen change and
	// the child confirming it received the terminal's cursor report.
	notify.Close()
	if _, err := resume.WriteString("go\n"); err != nil {
		t.Fatal(err)
	}
	ack.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := ack.Read(make([]byte, 1)); err != nil {
		t.Fatalf("detached terminal did not answer: %v", err)
	}
	if r := visit(`{"op":"snapshot"}`); r.Error != "" || !r.Alternate || !strings.Contains(r.Screen, "away "+pid) {
		t.Fatalf("lost detached output: %+v", r)
	}
	if r := visit(`{"op":"input","text":"test\n"}`); r.Error != "" {
		t.Fatal(r.Error)
	}
	for {
		r := visit(`{"op":"snapshot"}`)
		if r.ExitCode != nil {
			if r.Error != "" || *r.ExitCode != 0 || !strings.Contains(r.Screen, "received test on "+pid) {
				t.Fatalf("incomplete final snapshot: %+v", r)
			}
			break
		}
		if r.Error != "" || ctx.Err() != nil {
			t.Fatalf("waiting for exit: %+v, %v", r, ctx.Err())
		}
		time.Sleep(10 * time.Millisecond)
	}

	// An incomplete request must not delay shutdown until the I/O deadline.
	conn := connect()
	defer conn.Close()
	if _, err := io.WriteString(conn, `{"op":`); err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown blocked by client")
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("socket directory left behind: %v", err)
	}
}
