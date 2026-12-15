package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/bluegardenproject/tracks/packages/protocol"
	"golang.org/x/sys/unix"
)

// Launch starts a new session leader, not a child of Core's controlling
// terminal. Bind before spawning so even a restart during startup can reach
// the new owner. Keep the record if the launch outcome is uncertain.
func Launch(path string, argv []string, dir string, env []string) (keep bool, err error) {
	exe, err := os.Executable()
	if err != nil {
		return false, err
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return false, err
	}
	defer listener.Close()
	socket, err := listener.File()
	if err != nil {
		return false, err
	}
	defer socket.Close()
	r, w, err := os.Pipe()
	if err != nil {
		return false, err
	}
	defer r.Close()
	defer w.Close()
	child := exec.Command(exe, append([]string{"host-session", "--"}, argv...)...)
	child.Dir = dir
	child.Env = env
	child.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	child.ExtraFiles = []*os.File{socket, w}
	if err := child.Start(); err != nil {
		return false, err
	}
	listener.SetUnlinkOnClose(false)
	listener.Close()
	socket.Close()
	w.Close()
	go child.Wait()

	r.SetReadDeadline(time.Now().Add(5 * time.Second))
	var failure string
	if err := json.NewDecoder(r).Decode(&failure); err != nil {
		return true, fmt.Errorf("supervisor startup unconfirmed; check list before retrying: %w", err)
	}
	if failure != "" {
		return false, errors.New(failure)
	}
	return true, nil
}

// Host runs in the separate process created by Launch. Only the initial
// acknowledgement uses the pipe; losing Core must not end a live PTY.
func Host(ctx context.Context, cmd *exec.Cmd) error {
	socket, ready := os.NewFile(3, "listener"), os.NewFile(4, "ready")
	unix.CloseOnExec(4)
	listener, err := net.FileListener(socket)
	socket.Close()
	if err != nil {
		return err
	}
	defer listener.Close()
	defer os.Remove(listener.Addr().String())
	s, err := start(cmd)
	if err != nil {
		_ = json.NewEncoder(ready).Encode(err.Error())
		return err
	}
	defer s.stop()
	_ = json.NewEncoder(ready).Encode("")
	ready.Close()
	return s.serve(ctx, listener)
}

// Call never retries a command: losing a response doesn't mean the child
// didn't see the input.
func Call(path, op string, req protocol.Request) (protocol.Terminal, *int, error) {
	var reply response
	conn, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		return reply.Terminal, nil, err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	msg := request{Op: op, Text: req.Text, Cols: req.Cols, Rows: req.Rows}
	if err := json.NewEncoder(conn).Encode(msg); err != nil {
		return reply.Terminal, nil, err
	}
	if err := json.NewDecoder(conn).Decode(&reply); err != nil {
		return reply.Terminal, nil, err
	}
	if reply.Error != "" {
		err = errors.New(reply.Error)
	}
	return reply.Terminal, reply.ExitCode, err
}
