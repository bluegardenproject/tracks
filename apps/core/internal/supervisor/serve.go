package supervisor

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/bluegardenproject/tracks/packages/protocol"
	"github.com/creack/pty"
)

// Run starts cmd once. Each connection is a short visit: one JSON request
// and one response. Keep the final screen and exit available until cancelled.
func Run(ctx context.Context, ready io.Writer, cmd *exec.Cmd) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// A fresh private directory avoids stale sockets and long worktree
	// paths exceeding the Unix socket address limit on macOS.
	dir, err := os.MkdirTemp("/tmp", "tracks-pty-")
	if err != nil {
		return err
	}
	defer os.Remove(dir)
	path := filepath.Join(dir, "session.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		return err
	}
	defer listener.Close()
	s, err := start(cmd)
	if err != nil {
		return err
	}
	defer s.stop()
	if _, err := fmt.Fprintln(ready, path); err != nil {
		return err
	}
	return s.serve(ctx, listener)
}

func (s *session) serve(ctx context.Context, listener net.Listener) error {
	stop := context.AfterFunc(ctx, func() { listener.Close() })
	defer stop()
	for {
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		interrupt := context.AfterFunc(ctx, func() { conn.Close() })
		stopped := s.visit(conn)
		interrupt()
		conn.Close()
		if stopped {
			return nil
		}
	}
}

type request struct {
	Op   string `json:"op"`
	Text string `json:"text"`
	Cols int    `json:"cols"`
	Rows int    `json:"rows"`
}

type response struct {
	protocol.Terminal
	Error    string `json:"error,omitempty"`
	ExitCode *int   `json:"exit_code,omitempty"`
}

func (s *session) visit(conn net.Conn) bool {
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	var req request
	var reply response
	stopped := false
	if err := json.NewDecoder(io.LimitReader(conn, 64<<10)).Decode(&req); err != nil {
		reply.Error = err.Error()
	} else if req.Op == "stop" || req.Op == "finish" {
		s.stop()
		reply = s.handle(request{Op: "status"})
		stopped = req.Op == "stop"
	} else {
		reply = s.handle(req)
	}
	// A slow viewer must never hold the emulator lock.
	_ = json.NewEncoder(conn).Encode(reply)
	return stopped
}

func (s *session) handle(req request) response {
	s.mu.Lock()
	if (req.Op == "input" || req.Op == "paste") && !s.closed && s.failure == nil {
		// A child may echo enough to fill the PTY before it consumes the
		// rest of the request. Let output keep updating the screen.
		s.mu.Unlock()
		if req.Op == "paste" {
			s.term.Paste(req.Text)
		} else {
			s.term.SendText(req.Text)
		}
		return response{}
	}
	defer s.mu.Unlock()
	if req.Op == "snapshot" {
		return s.snapshot()
	}
	if req.Op == "status" && (s.exit != nil || s.failure == nil) {
		return response{ExitCode: s.exit}
	}
	if s.failure != nil {
		return response{Error: s.failure.Error()}
	}
	if s.closed {
		return response{Error: "terminal closed"}
	}
	switch req.Op {
	case "resize":
		if req.Cols < 2 || req.Cols > 512 || req.Rows < 2 || req.Rows > 256 {
			return response{Error: "expected 2–512 columns and 2–256 rows"}
		}
		size := &pty.Winsize{Cols: uint16(req.Cols), Rows: uint16(req.Rows)}
		if err := pty.Setsize(s.master, size); err != nil {
			return response{Error: err.Error()}
		}
		s.term.Resize(req.Cols, req.Rows)
	default:
		return response{Error: "expected snapshot, input, paste or resize"}
	}
	return response{}
}

func (s *session) snapshot() response {
	t := s.term
	cursor := t.CursorPosition()
	r := response{ExitCode: s.exit, Terminal: protocol.Terminal{
		Screen: t.Render(), Cols: t.Width(), Rows: t.Height(),
		CursorX: cursor.X, CursorY: cursor.Y, CursorHidden: t.CursorHidden(),
		Alternate: t.IsAltScreen(),
	}}
	if s.failure != nil {
		r.Error = s.failure.Error()
	}
	for i := range t.ScrollbackLen() {
		r.Scrollback = append(r.Scrollback, t.Scrollback().Line(i).Render())
	}
	return r
}
