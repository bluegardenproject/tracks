package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

func contactCore(socket, operation string) (present bool, err error) {
	// A missing path may even be too long to dial. Leave profile
	// validation and its actionable diagnostics to Core.
	if _, err := os.Lstat(socket); errors.Is(err, os.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	r := exchange(socket, protocol.Request{Op: operation})
	var op *net.OpError
	if errors.As(r.err, &op) && op.Op == "dial" &&
		(errors.Is(r.err, os.ErrNotExist) || errors.Is(r.err, syscall.ECONNREFUSED)) {
		return false, nil
	}
	if r.err != nil {
		return false, r.err
	}
	if r.Error != "" {
		return true, errors.New(r.Error)
	}
	return true, nil
}

func ensureCore(socket string) error {
	if present, err := contactCore(socket, "hello"); present || err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return err
	}
	// Keep startup diagnostics without tying Core's stderr to Terminal's lifetime.
	stderr, err := os.CreateTemp("", "tracks-core-start-*")
	if err != nil {
		return err
	}
	defer stderr.Close()
	if err := os.Remove(stderr.Name()); err != nil {
		return err
	}
	cmd := exec.Command(filepath.Join(filepath.Dir(exe), "tracks-core-v4"), "serve")
	cmd.Dir = "/"
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start Core beside Terminal: %w", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	// Two clients may start together. Core's profile lock selects the
	// owner; either client may connect to that owner, even if its child lost.
	deadline := time.NewTimer(12 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case err := <-done:
			var buf [4096]byte
			n, _ := stderr.ReadAt(buf[:], 0)
			if msg := strings.TrimSpace(string(buf[:n])); msg != "" {
				err = errors.New(msg)
			}
			if err == nil || !strings.Contains(err.Error(), "cannot lock profile") {
				if err == nil {
					err = errors.New("process exited before becoming ready")
				}
				return fmt.Errorf("start Core: %w", err)
			}
		case <-tick.C:
			if present, err := contactCore(socket, "hello"); present || err != nil {
				return err
			}
		case <-deadline.C:
			return fmt.Errorf("timed out waiting for Core at %s; check tracks-core-v4 serve", socket)
		}
	}
}

func stopCore(socket string) error {
	_, err := contactCore(socket, "shutdown")
	return err
}
