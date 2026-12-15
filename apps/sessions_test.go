package apps_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

func testSessions(t *testing.T, binary string) {
	home, err := os.MkdirTemp("/tmp", "core-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(home)
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	state := filepath.Join(home, "state", "tracks-v4")
	socket := filepath.Join(state, "core.sock")
	command := func() *exec.Cmd {
		cmd := exec.CommandContext(ctx, binary, "serve")
		cmd.Dir = home
		cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + home, "XDG_CONFIG_HOME=" + home + "/config", "XDG_STATE_HOME=" + home + "/state"}
		return cmd
	}
	startCore := func() *exec.Cmd {
		t.Helper()
		cmd := command()
		cmd.Stderr = os.Stderr
		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		line, err := bufio.NewReader(out).ReadString('\n')
		if err != nil || strings.TrimSpace(line) != socket {
			cmd.Process.Kill()
			cmd.Wait()
			t.Fatalf("Core readiness %q: %v", line, err)
		}
		return cmd
	}
	core := startCore()
	defer func() {
		if core.ProcessState == nil {
			core.Process.Kill()
			core.Wait()
		}
		// Even if an assertion failed with Core offline, retire every
		// supervisor started in this disposable profile.
		entries, _ := os.ReadDir(state)
		for _, entry := range entries {
			if entry.Type()&os.ModeSocket != 0 && entry.Name() != "core.sock" {
				retire(filepath.Join(state, entry.Name()))
			}
		}
	}()
	if out, err := command().CombinedOutput(); err == nil || !strings.Contains(string(out), "cannot lock profile") {
		t.Fatalf("second Core: %s, %v", out, err)
	}
	call := func(req protocol.Request) protocol.Reply {
		t.Helper()
		if req.Version == 0 {
			req.Version = protocol.Version
		}
		var reply protocol.Reply
		err := exchange(socket, req, &reply)
		if err != nil || reply.Version != protocol.Version {
			t.Fatalf("%s: %+v, %v", req.Op, reply, err)
		}
		return reply
	}
	must := func(req protocol.Request) protocol.Reply {
		t.Helper()
		reply := call(req)
		if reply.Error != "" {
			t.Fatalf("%s: %s", req.Op, reply.Error)
		}
		return reply
	}
	if r := must(protocol.Request{Op: "hello"}); !slices.Contains(r.Capabilities, "attach") {
		t.Fatalf("missing capabilities: %+v", r)
	}
	if r := call(protocol.Request{Op: "start", Version: protocol.Version + 1, Argv: []string{"/bin/true"}}); !strings.Contains(r.Error, "incompatible") {
		t.Fatalf("incompatible start: %+v", r)
	}
	if r := call(protocol.Request{Op: "start", Argv: []string{"/missing/command"}}); r.Error == "" {
		t.Fatal("accepted failed launch")
	}
	list := func() []protocol.Session { return must(protocol.Request{Op: "list"}).Sessions }
	if len(list()) != 0 {
		t.Fatal("invalid start changed the registry")
	}
	start := func(script string) string {
		t.Helper()
		r := must(protocol.Request{Op: "start", Dir: home, Argv: []string{"/bin/sh", "-ec", script}})
		if r.Session == nil || r.Session.ID == "" {
			t.Fatal("missing session ID")
		}
		return r.Session.ID
	}
	attach := func(id, want string) protocol.Reply {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			r := must(protocol.Request{Op: "attach", ID: id})
			if r.Session == nil || r.Session.ID != id || r.Terminal == nil {
				t.Fatalf("incomplete attachment: %+v", r)
			}
			if strings.Contains(r.Terminal.Screen, want) {
				return r
			}
			if r.Session.ExitCode != nil || time.Now().After(deadline) {
				t.Fatalf("missing %q in %q", want, r.Terminal.Screen)
			}
		}
	}
	live := start(`
		stty -echo
		echo "$$" >> launches
		printf 'ready %s' "$$"
		read -r answer
		printf '\n%s from %s\n' "$answer" "$$"
		stty size
		read -r more
	`)
	away := start(`
		printf waiting
		while [ ! -f finish ]; do sleep 0.05; done
		printf '\nfinished'
		exit 23
	`)
	ready := strings.TrimSpace(attach(live, "ready ").Terminal.Screen)
	attach(away, "waiting")
	if r := call(protocol.Request{Version: protocol.Version + 1, Op: "stop", ID: live}); !strings.Contains(r.Error, "incompatible") {
		t.Fatalf("incompatible stop: %+v", r)
	}
	if err := core.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	core.Wait()
	if err := os.WriteFile(filepath.Join(home, "finish"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	// The supervisor publishes exit only after draining the final PTY output.
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		var status struct {
			ExitCode *int `json:"exit_code"`
		}
		if err := exchange(filepath.Join(state, away), protocol.Request{Op: "status"}, &status); err != nil {
			t.Fatal(err)
		}
		if status.ExitCode != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("supervisor did not publish exit while Core was down")
		}
	}
	core = startCore()
	records := list()
	if len(records) != 2 {
		t.Fatalf("after restart: %+v", records)
	}
	for _, r := range records {
		if !(r.ID == live && r.State == "running" || r.ID == away && exited(r, 23)) {
			t.Fatalf("unexpected recovery: %+v", r)
		}
	}
	attach(away, "finished")
	attach(live, ready)
	must(protocol.Request{Op: "resize", ID: live, Cols: 97, Rows: 32})
	must(protocol.Request{Op: "paste", ID: live, Text: "hello"})
	must(protocol.Request{Op: "input", ID: live, Text: "\n"})
	screen := attach(live, "32 97").Terminal
	if screen.Cols != 97 || screen.Rows != 32 || !strings.Contains(screen.Screen, "hello from "+strings.TrimPrefix(ready, "ready ")) {
		t.Fatalf("lost PTY: %+v", screen)
	}
	if starts, err := os.ReadFile(filepath.Join(home, "launches")); err != nil || string(starts) != strings.TrimPrefix(ready, "ready ")+"\n" {
		t.Fatalf("unexpected launches %q: %v", starts, err)
	}
	must(protocol.Request{Op: "stop", ID: live})
	if r := call(protocol.Request{Op: "attach", ID: live}); r.Error == "" {
		t.Fatal("stopped session still attached")
	}

	lost := start("printf ready; read -r line")
	attach(lost, "ready")
	if err := core.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	if err := core.Wait(); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{lost, away} {
		if err := retire(filepath.Join(state, id)); err != nil {
			t.Fatal(err)
		}
	}
	core = startCore()
	records = list()
	if len(records) != 2 {
		t.Fatalf("missing durable records: %+v", records)
	}
	for _, r := range records {
		if !(r.ID == lost && r.State == "interrupted" && r.ExitCode == nil || r.ID == away && exited(r, 23)) {
			t.Fatalf("lost supervisor: %+v", r)
		}
	}
	must(protocol.Request{Op: "stop", ID: away})
	if r := call(protocol.Request{Op: "stop", ID: lost}); r.Error == "" {
		t.Fatal("claimed to have stopped an unobservable child")
	}
}

func exited(s protocol.Session, code int) bool {
	return s.State == "exited" && s.ExitCode != nil && *s.ExitCode == code
}

func exchange(path string, req protocol.Request, reply any) error {
	conn, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(8 * time.Second))
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return err
	}
	return json.NewDecoder(conn).Decode(reply)
}

func retire(path string) error {
	var r protocol.Reply
	if err := exchange(path, protocol.Request{Op: "stop"}, &r); err != nil {
		return err
	}
	if r.Error != "" {
		return errors.New(r.Error)
	}
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return fmt.Errorf("supervisor still listening at %s", path)
}
