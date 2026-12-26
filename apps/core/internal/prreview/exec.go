package prreview

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

var (
	opTimeout     = 30 * time.Second
	ghTimeout     = 60 * time.Second
	claudeTimeout = 5 * time.Minute
)

const stderrProbe = 8 << 10

var (
	errTooLarge = errors.New("output exceeds its size limit")
	errTimeout  = errors.New("timed out")
)

// child describes one external process. Nothing is inherited: the environment
// is exactly env, the working directory is dir, and stdin is exactly stdin.
type child struct {
	name    string
	args    []string
	env     []string
	dir     string
	stdin   string
	limit   int
	timeout time.Duration
}

// result carries what a child produced. Its stderr is never exposed: only the
// coarse class derived from it by classify.
type result struct {
	stdout []byte
	class  stderrClass
}

type stderrClass int

const (
	stderrUnknown stderrClass = iota
	stderrAuth
	stderrNotFound
	stderrTooBig
	stderrTransient
)

// classify reduces a child's stderr to a fixed vocabulary so that its text,
// which can quote tokens or attacker-controlled content, never leaves this package.
func classify(stderr []byte) stderrClass {
	s := strings.ToLower(string(stderr))
	switch {
	case strings.Contains(s, "diff exceeded") || strings.Contains(s, "too_large") || strings.Contains(s, "too large"):
		return stderrTooBig
	case strings.Contains(s, "gh auth login") || strings.Contains(s, "authentication") || strings.Contains(s, "bad credentials") ||
		strings.Contains(s, "http 401") || strings.Contains(s, "not logged in") || strings.Contains(s, "gh_token"):
		return stderrAuth
	case strings.Contains(s, "could not resolve") || strings.Contains(s, "not found") || strings.Contains(s, "http 404"):
		return stderrNotFound
	case strings.Contains(s, "http 502"), strings.Contains(s, "http 503"), strings.Contains(s, "http 504"):
		return stderrTransient
	}
	return stderrUnknown
}

type limitWriter struct {
	buf      bytes.Buffer
	max      int
	exceeded bool
	stop     context.CancelFunc
}

func (w *limitWriter) Write(p []byte) (int, error) {
	if w.buf.Len()+len(p) > w.max {
		w.exceeded = true
		w.stop()
		return 0, errTooLarge
	}
	return w.buf.Write(p)
}

type headWriter struct{ buf bytes.Buffer }

func (w *headWriter) Write(p []byte) (int, error) {
	if room := stderrProbe - w.buf.Len(); room > 0 {
		w.buf.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

// run executes c and kills its whole process group when ctx ends, the time
// bound passes or the output outgrows c.limit. The error never contains
// child output.
func run(ctx context.Context, c child) (result, error) {
	path, err := exec.LookPath(c.name)
	if err != nil {
		return result{}, fmt.Errorf("%s was not found on PATH", c.name)
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	out := &limitWriter{max: c.limit, stop: cancel}
	var errOut headWriter
	cmd := exec.CommandContext(ctx, path, c.args...)
	cmd.Env = c.env
	cmd.Dir = c.dir
	if c.stdin != "" {
		cmd.Stdin = strings.NewReader(c.stdin)
	}
	cmd.Stdout = out
	cmd.Stderr = &errOut
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	runErr := cmd.Run()
	switch {
	case out.exceeded:
		return result{}, errTooLarge
	case ctx.Err() == context.DeadlineExceeded:
		return result{}, errTimeout
	case ctx.Err() != nil:
		return result{}, context.Canceled
	case runErr != nil:
		var exit *exec.ExitError
		if errors.As(runErr, &exit) {
			return result{class: classify(errOut.buf.Bytes())}, fmt.Errorf("exited with %s", exitText(exit))
		}
		return result{}, errors.New("could not run")
	}
	return result{stdout: out.buf.Bytes()}, nil
}

func exitText(e *exec.ExitError) string {
	if e.ExitCode() >= 0 {
		return fmt.Sprintf("status %d", e.ExitCode())
	}
	return "a signal"
}

// baseEnv is the allowlist every child gets. Credentials, GitHub and Tracks
// variables of the caller are never in it.
func baseEnv() []string {
	return pick("PATH", "HOME", "USER", "LOGNAME", "LANG", "LC_ALL", "LC_CTYPE", "TMPDIR", "TZ",
		"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME",
		"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "NO_PROXY", "no_proxy",
		"ALL_PROXY", "all_proxy", "SSL_CERT_FILE", "SSL_CERT_DIR")
}

func pick(names ...string) []string {
	var env []string
	for _, name := range names {
		if v, ok := os.LookupEnv(name); ok && !strings.ContainsRune(v, 0) {
			env = append(env, name+"="+v)
		}
	}
	return env
}
