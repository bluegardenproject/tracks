package apps_test

import (
	"bufio"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"charm.land/cvt"
	"github.com/bluegardenproject/tracks/packages/protocol"
	"github.com/charmbracelet/x/ansi"
	"github.com/creack/pty"
)

// Exercise the actual terminal application through a second PTY. Inspect
// what a terminal displays, not fragments of Bubble Tea's differential output.
func testTerminal(t *testing.T, bin string, interactive bool) {
	home, err := os.MkdirTemp("/tmp", "terminal-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(home)
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	state := filepath.Join(home, "state", "tracks-v4")
	socket := filepath.Join(state, "core.sock")
	dir := home
	if interactive {
		dir = setupAgent(t, home)
	}
	command := func(name string, args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, filepath.Join(bin, name), args...)
		cmd.Dir = dir
		cmd.Env = []string{"PATH=/bin:/usr/bin", "SHELL=/bin/sh", "TERM=xterm-256color", "HOME=" + home, "XDG_CONFIG_HOME=" + home + "/config", "XDG_STATE_HOME=" + home + "/state"}
		if interactive {
			cmd.Env = append(cmd.Env, "PATH="+home+"/bin:/bin:/usr/bin", "TRACKS_ID=old", "GIT_DIR=/missing", "TMUX=old")
		}
		return cmd
	}
	startCore := func() *exec.Cmd {
		t.Helper()
		cmd := command("tracks-core-v4", "serve")
		cmd.Stderr = os.Stderr
		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		if path, err := bufio.NewReader(out).ReadString('\n'); err != nil || strings.TrimSpace(path) != socket {
			cmd.Process.Kill()
			cmd.Wait()
			t.Fatalf("Core readiness: %q %v", path, err)
		}
		return cmd
	}
	core := startCore()
	defer func() {
		if core.ProcessState == nil {
			core.Process.Kill()
			core.Wait()
		}
		entries, _ := os.ReadDir(state)
		for _, e := range entries {
			if e.Type()&os.ModeSocket != 0 && e.Name() != "core.sock" {
				retire(filepath.Join(state, e.Name()))
			}
		}
	}()
	cmd := command("tracks-v4")
	pt, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: 128, Rows: 38})
	if err != nil {
		t.Fatal(err)
	}
	term := cvt.NewSafeEmulator(128, 38)
	defer func() {
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
		pt.Close()
		term.Close()
	}()
	go io.Copy(term, pt)
	go io.Copy(pt, term)
	send := func(s string) {
		t.Helper()
		if _, err := io.WriteString(pt, s); err != nil {
			t.Fatal(err)
		}
	}
	wait := func(want string) string {
		t.Helper()
		for deadline := time.Now().Add(6 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			screen := ansi.Strip(term.Render())
			if strings.Contains(screen, want) {
				return screen
			}
			if time.Now().After(deadline) {
				t.Fatalf("missing %q:\n%s", want, screen)
			}
		}
	}
	wait("Connected")
	wait("No sessions yet")
	quit := func() {
		t.Helper()
		send("\x02qquit\r")
		wait("Quit Terminal?")
		send("\x1b[B\r")
		if err := cmd.Wait(); err != nil {
			t.Fatal(err)
		}
	}
	if interactive {
		exerciseTrack(t, home, dir, socket, send, wait, func() {
			if err := core.Process.Kill(); err != nil {
				t.Fatal(err)
			}
			core.Wait()
			wait("Reconnecting")
			write(t, filepath.Join(home, "continue"), "")
			for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
				if _, err := os.Stat(filepath.Join(home, "done")); err == nil {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("agent stalled during downtime")
				}
			}
			core = startCore()
			wait("Connected")
		})
		quit()
		return
	}
	send("\x1b[<0;119;2M\x1b[<0;119;2m")
	wait("running · 92×32")
	send("stty -echo; printf 'original=%s\\n' $$; read -r value; printf 'resumed=%s %s\\n' $$ \"$value\"; stty size\r")
	var pid string
	original := regexp.MustCompile(`original=([0-9]+)`)
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		matches := original.FindStringSubmatch(wait("original="))
		if len(matches) == 2 {
			pid = matches[1]
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no shell PID")
		}
	}
	send("\x02q")
	wait("type to filter")
	send("\x1b")
	wait("Ctrl+B d Home")
	send("\x02d")
	wait("Grand Central · 1")
	send("\r")
	wait("original=" + pid)
	if err := core.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	core.Wait()
	wait("Reconnecting")
	send("exit 55\r")
	core = startCore()
	wait("Connected")
	wait("original=" + pid)
	term.Resize(90, 24)
	if err := pty.Setsize(pt, &pty.Winsize{Cols: 90, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	wait("running · 54×18")
	send("\x1b[200~界\x1b[201~\r")
	wait("resumed=" + pid + " 界")
	wait("18 54")
	send("i=1; while [ $i -le 35 ]; do echo output-$i; i=$((i+1)); done\r")
	wait("output-35")
	send("\x1b[<64;45;8M")
	wait("Scrollback")
	send("\x1b")
	wait("output-35")
	send("exit 7\r")
	wait("exited (7)")
	send("\x02x")
	wait("Stop and remove session")
	send("\x1b[B\r")
	wait("No sessions yet")
	quit()
	var reply protocol.Reply
	if err := exchange(socket, protocol.Request{Version: protocol.Version, Op: "list"}, &reply); err != nil || reply.Error != "" || len(reply.Sessions) != 0 {
		t.Fatalf("stop left a session: %+v, %v", reply, err)
	}
}
