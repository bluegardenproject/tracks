// Package openurl opens a link in the user's browser: `open` on macOS,
// `xdg-open` on Linux, https URLs only, never through a shell. What may
// open and with which command is a pure decision; Open launches it.
package openurl

import (
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"time"
	"unicode"
)

// MaxLen is the longest URL that opens, in bytes.
const MaxLen = 2048

// settle is how long Open waits to see the opener fail before it leaves
// it to run.
const settle = 3 * time.Second

// Check says why raw may not be opened, nil when it may: an absolute
// https URL with a host and no user, free of spaces and control
// characters, at most MaxLen bytes.
func Check(raw string) error {
	switch {
	case raw == "":
		return errors.New("no link to open")
	case len(raw) > MaxLen:
		return fmt.Errorf("the link is longer than %d bytes", MaxLen)
	case strings.IndexFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || !unicode.IsPrint(r) }) >= 0:
		return errors.New("the link has spaces or control characters")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || !strings.HasPrefix(raw, "https://") {
		return errors.New("only https links open")
	}
	return nil
}

// Command is the command that opens raw on goos, its name and
// arguments: the URL is one argument, so no shell reads it.
func Command(goos, raw string) (string, []string, error) {
	if err := Check(raw); err != nil {
		return "", nil, err
	}
	switch goos {
	case "darwin":
		return "open", []string{raw}, nil
	case "linux":
		return "xdg-open", []string{raw}, nil
	}
	return "", nil, fmt.Errorf("opening links isn't supported on %s", goos)
}

// Open opens raw in the browser, detached: it returns once the opener
// is running, and its error if that fails or it exits at once with one.
func Open(raw string) error {
	name, args, err := Command(runtime.GOOS, raw)
	if err != nil {
		return err
	}
	var stderr limited
	cmd := exec.Command(name, args...)
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("couldn't run %s: %w", name, err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			if msg := strings.TrimSpace(stderr.String()); msg != "" {
				return fmt.Errorf("%s failed: %s", name, firstLine(msg))
			}
			return fmt.Errorf("%s failed: %w", name, err)
		}
	case <-time.After(settle):
	}
	return nil
}

// maxStderr is how much of the opener's stderr Open keeps.
const maxStderr = 1024

// limited is a buffer that keeps the first maxStderr bytes written.
type limited struct{ b strings.Builder }

func (l *limited) Write(p []byte) (int, error) {
	if room := maxStderr - l.b.Len(); room > 0 {
		l.b.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

func (l *limited) String() string { return l.b.String() }

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}
