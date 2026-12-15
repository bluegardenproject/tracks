package apps_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"charm.land/cvt"
	"github.com/bluegardenproject/tracks/packages/protocol"
	"github.com/charmbracelet/x/ansi"
	"github.com/creack/pty"
)

func testLauncher(t *testing.T, bin string) {
	home, err := os.MkdirTemp("/tmp", "launch-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(home)
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	state := filepath.Join(home, "state", "tracks-v4")
	socket := filepath.Join(state, "core.sock")
	command := func(args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, filepath.Join(bin, "tracks-v4"), args...)
		cmd.Dir = home
		cmd.Env = []string{"PATH=/bin:/usr/bin", "TERM=xterm-256color", "HOME=" + home,
			"XDG_CONFIG_HOME=" + home + "/config", "XDG_STATE_HOME=" + home + "/state"}
		return cmd
	}
	defer func() {
		entries, _ := os.ReadDir(state)
		for _, e := range entries {
			if e.Type()&os.ModeSocket != 0 && e.Name() != "core.sock" {
				retire(filepath.Join(state, e.Name()))
			}
		}
		var reply protocol.Reply
		_ = exchange(socket, protocol.Request{Version: protocol.Version, Op: "shutdown"}, &reply)
	}()
	open := func(args ...string) func(string) {
		t.Helper()
		cmd := command(args...)
		pt, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: 100, Rows: 28})
		if err != nil {
			t.Fatal(err)
		}
		term := cvt.NewSafeEmulator(100, 28)
		go io.Copy(term, pt)
		go io.Copy(pt, term)
		return func(text string) {
			t.Helper()
			defer term.Close()
			defer pt.Close()
			for deadline := time.Now().Add(8 * time.Second); ; time.Sleep(20 * time.Millisecond) {
				screen := ansi.Strip(term.Render())
				if strings.Contains(screen, text) && strings.Contains(screen, "Connected") {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("expected %q in %s", text, screen)
				}
			}
			if _, err := io.WriteString(pt, "\x02qquit\r\x1b[B\r"); err != nil {
				t.Fatal(err)
			}
			if err := cmd.Wait(); err != nil {
				t.Fatal(err)
			}
		}
	}
	call := func(op, id string) protocol.Reply {
		t.Helper()
		var r protocol.Reply
		if err := exchange(socket, protocol.Request{Version: protocol.Version, Op: op, ID: id}, &r); err != nil || r.Error != "" {
			t.Fatalf("%s: %v %s", op, err, r.Error)
		}
		return r
	}
	stop := func() {
		t.Helper()
		if out, err := command("stop-core").CombinedOutput(); err != nil {
			t.Fatalf("stop-core: %s %v", out, err)
		}
		if _, err := os.Lstat(socket); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("listener still present")
		}
	}

	first := open("--", "/bin/sh", "-c", `echo "alive $$"; read -r line`)
	second := open()
	first("alive ")
	second("Grand Central · 1")
	sessions := call("list", "").Sessions
	if len(sessions) != 1 {
		t.Fatalf("expected a single launch, got %+v", sessions)
	}
	id := sessions[0].ID
	before := call("attach", id).Terminal.Screen
	var bad protocol.Reply
	if err := exchange(socket, protocol.Request{Op: "shutdown", Version: protocol.Version + 1}, &bad); err != nil || bad.Error == "" {
		t.Fatalf("incompatible shutdown: %+v %v", bad, err)
	}
	call("hello", "")
	stop()

	stale, err := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	stale.SetUnlinkOnClose(false)
	stale.Close()
	open()("Grand Central · 1")
	if after := call("attach", id); after.Session.State != "running" || after.Terminal.Screen != before {
		t.Fatalf("lost live session across preview restart: %+v", after)
	}
	call("stop", id)
	checkDrain(t, socket)

	write(t, socket, "keep")
	if out, err := command().CombinedOutput(); err == nil || !strings.Contains(string(out), "non-socket") || read(t, socket) != "keep" {
		t.Fatalf("startup error: %q %v", out, err)
	}
}

func checkDrain(t *testing.T, socket string) {
	t.Helper()
	conn, err := net.DialTimeout("unix", socket, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	call := func(op string) protocol.Request { return protocol.Request{Op: op, Version: protocol.Version} }
	done := make(chan error, 1)
	go func() {
		var reply protocol.Reply
		done <- exchange(socket, call("shutdown"), &reply)
	}()
	for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Lstat(socket); errors.Is(err, os.ErrNotExist) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("Core did not close the listener")
		}
	}
	select {
	case err := <-done:
		t.Fatalf("shutdown completed with a request outstanding: %v", err)
	default:
	}
	if err := json.NewEncoder(conn).Encode(call("hello")); err != nil {
		t.Fatal(err)
	}
	var reply protocol.Reply
	if err := json.NewDecoder(conn).Decode(&reply); err != nil || reply.Version != protocol.Version {
		t.Fatalf("in-flight request: %+v %v", reply, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
