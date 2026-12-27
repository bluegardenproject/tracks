// Package core serves the headless local Tracks API. Core owns the registry;
// supervisors, not the listener or its clients, own the running programs.
package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/bluegardenproject/tracks/apps/core/internal/store"
	"github.com/bluegardenproject/tracks/apps/internal/profile"
	"github.com/bluegardenproject/tracks/packages/protocol"
	"golang.org/x/sys/unix"
)

// Run holds the profile lock until the listener and all requests have drained.
func Run(ctx context.Context, paths profile.Paths, ready io.Writer) error {
	// A client may relaunch immediately on acknowledgement. Drain requests
	// and release the database and profile lock before replying to shutdown.
	var shutdownMu sync.Mutex
	var shutdown []net.Conn
	defer func() {
		for _, conn := range shutdown {
			_ = json.NewEncoder(conn).Encode(protocol.Reply{Version: protocol.Version})
			conn.Close()
		}
	}()
	lock, err := lockProfile(paths.State)
	if err != nil {
		return err
	}
	defer lock.Close()
	db, err := store.Open(filepath.Join(paths.State, "core.db"))
	if err != nil {
		return err
	}
	defer db.Close()
	service, err := recoverSessions(paths.State, db)
	if err != nil {
		return err
	}
	defer service.stopRuns()
	if info, err := os.Lstat(paths.Socket); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return fmt.Errorf("refusing to replace non-socket %s", paths.Socket)
		}
		if err := os.Remove(paths.Socket); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	listener, err := net.Listen("unix", paths.Socket)
	if err != nil {
		return err
	}
	defer listener.Close()
	if _, err := fmt.Fprintln(ready, paths.Socket); err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { listener.Close() })
	defer stop()
	var clients sync.WaitGroup
	defer clients.Wait()
	for {
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		clients.Go(func() {
			interrupt := context.AfterFunc(ctx, func() { conn.Close() })
			defer interrupt()
			if service.serve(conn) {
				shutdownMu.Lock()
				shutdown = append(shutdown, conn)
				shutdownMu.Unlock()
				listener.Close()
				return
			}
			conn.Close()
		})
	}
}

func lockProfile(dir string) (*os.File, error) {
	if len(dir)+1+idSize >= len(unix.RawSockaddrUnix{}.Path) {
		return nil, errors.New("state path too long for session sockets; use a shorter XDG_STATE_HOME")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode().Perm()&0077 != 0 || int(info.Sys().(*syscall.Stat_t).Uid) != os.Geteuid() {
		return nil, fmt.Errorf("expected a private state directory owned by this user: %s", dir)
	}
	lock, err := os.OpenFile(filepath.Join(dir, "core.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		lock.Close()
		return nil, fmt.Errorf("cannot lock profile (is Core already running?): %w", err)
	}
	return lock, nil
}

func (c *service) serve(conn net.Conn) (shutdown bool) {
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	var req protocol.Request
	var reply protocol.Reply
	err := json.NewDecoder(io.LimitReader(conn, 64<<10)).Decode(&req)
	if err == nil {
		if req.Op == "create_track" || req.Op == "end_track" || req.Op == "register_repository" ||
			req.Op == "team_plan" || req.Op == "team_accept" || req.Op == "team_report" || req.Op == "team_dispatch" || req.Op == "team_release" ||
			req.Op == "inspect_git_plugin" || req.Op == "install_git_plugin" || req.Op == "update_git_plugin" {
			conn.SetWriteDeadline(time.Now().Add(3 * time.Minute))
		}
		reply, err = c.call(req)
	}
	reply.Version = protocol.Version
	if err != nil {
		reply.Error = err.Error()
	} else if req.Op == "shutdown" {
		conn.SetWriteDeadline(time.Now().Add(3 * time.Minute))
		return true
	}
	_ = json.NewEncoder(conn).Encode(reply)
	return false
}

func (c *service) call(req protocol.Request) (protocol.Reply, error) {
	if req.Version != protocol.Version {
		return protocol.Reply{}, fmt.Errorf("incompatible API version %d; Core supports %d", req.Version, protocol.Version)
	}
	switch req.Op {
	case "hello":
		return protocol.Reply{Capabilities: []string{
			"start", "list", "attach", "input", "paste", "resize", "stop", "create_track", "end_track", "shutdown",
			"create_station", "rename_station", "remove_station", "set_agent",
			"register_repository", "unassign_repository", "forget_repository",
			"inspect_plugin", "install_plugin", "remove_plugin", "enable_plugin", "disable_plugin", "plugin_catalogue",
			"inspect_git_plugin", "install_git_plugin", "update_git_plugin",
			"grant_workflow", "revoke_workflow", "start_workflow", "get_run", "cancel_run", "forget_run", "decide_run",
			"team_get", "team_enable", "team_plan", "team_send", "team_report", "team_accept",
			"team_answer", "team_cancel", "team_dispatch", "team_release",
		}}, nil
	case "team_get", "team_enable", "team_plan", "team_send", "team_report", "team_accept",
		"team_answer", "team_cancel", "team_dispatch", "team_release":
		return c.collaborate(req)
	case "grant_workflow", "revoke_workflow", "start_workflow", "get_run", "cancel_run", "forget_run", "decide_run":
		return c.workflows(req)
	case "inspect_git_plugin", "install_git_plugin", "update_git_plugin":
		return c.gitPlugin(req)
	case "inspect_plugin", "install_plugin", "remove_plugin", "enable_plugin", "disable_plugin", "plugin_catalogue":
		return c.plugins(req)
	case "create_station", "rename_station", "remove_station", "set_agent",
		"register_repository", "unassign_repository", "forget_repository":
		return c.configure(req)
	case "shutdown":
		return protocol.Reply{}, nil
	case "create_track":
		return c.createTrack(req)
	case "start":
		return c.start(req)
	case "list":
		return c.list()
	case "attach", "input", "paste", "resize", "stop", "end_track":
		return c.visit(req)
	default:
		return protocol.Reply{}, fmt.Errorf("unknown operation %q", req.Op)
	}
}
