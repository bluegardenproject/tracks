// Package supervisor owns one interactive process and its terminal independently
// of the clients inspecting it. Its local protocol is private to the PTY proof.
package supervisor

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"charm.land/cvt"
	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

const (
	initialCols = 80
	initialRows = 24
	historySize = 256
)

type session struct {
	cmd    *exec.Cmd
	master *os.File
	done   chan struct{}

	mu      sync.Mutex
	term    *cvt.SafeEmulator
	closed  bool
	exit    *int
	failure error
}

func start(cmd *exec.Cmd) (*session, error) {
	master, tty, err := pty.Open()
	if err != nil {
		return nil, err
	}
	defer tty.Close()
	defer master.Close()
	if err := pty.Setsize(master, &pty.Winsize{Cols: initialCols, Rows: initialRows}); err != nil {
		return nil, err
	}

	// Register a nonblocking master with Go's poller on both Darwin and
	// Linux. A blocking descriptor can't interrupt a read on shutdown.
	fd, err := unix.FcntlInt(master.Fd(), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	if err := unix.SetNonblock(fd, true); err != nil {
		unix.Close(fd)
		return nil, err
	}
	pt := os.NewFile(uintptr(fd), master.Name())
	if err := pt.SetDeadline(time.Time{}); err != nil {
		pt.Close()
		return nil, fmt.Errorf("PTY deadlines: %w", err)
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = tty, tty, tty
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	cmd.Env = append(cmd.Environ(), "TERM=xterm-256color")
	if err := cmd.Start(); err != nil {
		pt.Close()
		return nil, err
	}
	s := &session{
		cmd: cmd, master: pt, done: make(chan struct{}),
		term: cvt.NewSafeEmulator(initialCols, initialRows),
	}
	s.term.SetScrollbackSize(historySize)
	go s.run()
	return s, nil
}

func (s *session) run() {
	defer close(s.done)
	var pumps sync.WaitGroup
	pumps.Go(s.input)
	pumps.Go(s.output)
	err := s.cmd.Wait()
	// Drain trailing output before publishing exit. A descendant might
	// still hold the slave open after the supervised process has gone.
	s.master.SetReadDeadline(time.Now().Add(time.Second))
	pumps.Wait()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.master.Close()
	if s.cmd.ProcessState == nil {
		s.failure = err
		return
	}
	code := s.cmd.ProcessState.ExitCode()
	s.exit = &code
}

func (s *session) output() {
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.closed = true
		s.term.Close()
	}()
	buf := make([]byte, 32*1024)
	for {
		n, err := s.master.Read(buf)
		if n > 0 {
			s.mu.Lock()
			_, _ = s.term.Write(buf[:n])
			s.mu.Unlock()
		}
		if err != nil {
			// Only run sets a read deadline, after the child has exited.
			if !slaveClosed(err) && !errors.Is(err, os.ErrDeadlineExceeded) {
				s.killGroup()
				s.recordFailure(err)
			}
			return
		}
	}
}

func slaveClosed(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, unix.EIO) || errors.Is(err, unix.ENXIO)
}

// CVT sends both user input and terminal replies through this unbuffered
// pipe. Drain it even with no viewer, including after a failed PTY write.
func (s *session) input() {
	buf := make([]byte, 32*1024)
	for {
		n, err := s.term.Read(buf)
		if n > 0 {
			s.master.SetWriteDeadline(time.Now().Add(time.Second))
			if _, writeErr := s.master.Write(buf[:n]); writeErr != nil {
				if !slaveClosed(writeErr) {
					s.killGroup()
					// An outstanding terminal reply can hold mu until drained.
					defer s.recordFailure(writeErr)
				}
				io.Copy(io.Discard, s.term)
				return
			}
		}
		if err != nil {
			return
		}
	}
}

func (s *session) recordFailure(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failure = err
}

func (s *session) killGroup() {
	// Setsid made the child its group leader. Never target a remembered
	// group ID when stopping a session kept around for its final screen.
	p := s.cmd.Process
	if p.Pid > 1 && p.Signal(syscall.Signal(0)) == nil {
		if err := unix.Kill(-p.Pid, unix.SIGKILL); err != nil {
			p.Kill()
		}
	}
}

func (s *session) stop() {
	s.killGroup()
	<-s.done
}
