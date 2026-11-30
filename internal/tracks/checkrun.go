package tracks

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/check"
	"github.com/bluegardenproject/tracks/internal/shellx"
	"github.com/bluegardenproject/tracks/internal/tmux"
	"github.com/bluegardenproject/tracks/internal/trackwin"
)

// CheckTimeout bounds a check's run; past it, its pane is closed.
const CheckTimeout = 30 * time.Minute

// checkTimeout is CheckTimeout, shorter in tests.
var checkTimeout = CheckTimeout

// checkPoll is how often a run's watcher looks for its end.
var checkPoll = 300 * time.Millisecond

// tailBytes is how much of a log's end Tail reads.
const tailBytes = 64 << 10

// checkRun is a check running in a track: its command, and its result,
// or why it couldn't start, once done is closed.
type checkRun struct {
	command string
	done    chan struct{}
	result  CheckResult
	err     error
}

// runCheck runs c in a pane of window and waits for it, or for ctx; a
// run of c already under way with the same command is waited for
// instead, and one with another is refused.
func (s *Service) runCheck(ctx context.Context, id, window string, c plannedCheck, several bool) (CheckResult, error) {
	key := id + "\x00" + c.key()
	s.checkMu.Lock()
	if r := s.checkRuns[key]; r != nil {
		s.checkMu.Unlock()
		if r.command != c.command {
			name := c.Name
			if several {
				name += " in " + c.Repo
			}
			return CheckResult{}, Problem(fmt.Sprintf("Check %s is already running in this track, as: %s. "+
				"Run it again once that's done.", name, r.command))
		}
		res, err := waitRun(ctx, r)
		res.Joined = true
		return res, err
	}
	r := &checkRun{command: c.command, done: make(chan struct{})}
	if s.checkRuns == nil {
		s.checkRuns = map[string]*checkRun{}
	}
	s.checkRuns[key] = r
	s.checkMu.Unlock()
	// Starting may wait on an old pane's processes: the run is known
	// meanwhile, so others wait for it without holding checkMu.
	log, err := s.startCheck(id, window, c, several)
	if err != nil {
		s.endRun(key, r, CheckResult{}, err)
		return CheckResult{}, err
	}
	go s.watchCheck(key, r, window, c, log)
	return waitRun(ctx, r)
}

// endRun records r's result and lets its waiters go.
func (s *Service) endRun(key string, r *checkRun, res CheckResult, err error) {
	r.result, r.err = res, err
	s.checkMu.Lock()
	delete(s.checkRuns, key)
	s.checkMu.Unlock()
	close(r.done)
}

func waitRun(ctx context.Context, r *checkRun) (CheckResult, error) {
	select {
	case <-r.done:
		return r.result, r.err
	case <-ctx.Done():
		return CheckResult{}, ctx.Err()
	}
}

// checkLog is where track id's run of c keeps its output; its exit code
// goes beside it, in checkExit.
func (s *Service) checkLog(id string, c RepoCheck) string {
	return filepath.Join(s.HooksDir, id, "checks", strconv.FormatInt(c.repoID, 10), c.Name+".log")
}

func checkExit(log string) string { return strings.TrimSuffix(log, ".log") + ".exit" }

// startCheck opens c's pane, after closing the one an earlier run of c
// left open, and clearing its files. It returns the log's path.
func (s *Service) startCheck(id, window string, c plannedCheck, several bool) (string, error) {
	if s.HooksDir == "" {
		return "", errors.New("checks need a folder for their logs")
	}
	panes, err := s.Checkers.Panes(window)
	if err != nil {
		return "", err
	}
	if p, ok := checkPane(panes, c.key()); ok {
		if err := s.Checkers.StopPane(p); err != nil {
			return "", err
		}
	}
	log := s.checkLog(id, c.RepoCheck)
	if err := os.MkdirAll(filepath.Dir(log), 0o700); err != nil {
		return "", err
	}
	for _, f := range []string{log, checkExit(log), checkExit(log) + ".tmp"} {
		if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	}
	title := "check · " + c.Name
	if several {
		title = "check · " + c.Repo + " · " + c.Name
	}
	p := trackwin.Process{Title: title, Command: s.checkCommand(id, c, log)}
	if err := s.Checkers.AddCheck(window, c.worktree, p, c.key()); err != nil {
		return "", fmt.Errorf("start check %s: %w", c.Name, err)
	}
	return log, nil
}

// watchCheck waits for r to end, its pane to close or its time to run
// out, then records its result and lets its waiters go.
func (s *Service) watchCheck(key string, r *checkRun, window string, c plannedCheck, log string) {
	started := time.Now()
	state, code := s.awaitCheck(window, c.key(), log, started.Add(checkTimeout))
	tail, _ := readTail(log)
	s.endRun(key, r, CheckResult{Repo: c.Repo, Name: c.Name, Command: c.command, State: state, Code: code,
		Took: time.Since(started).Round(time.Second), Tail: tail, Log: log}, nil)
}

// awaitCheck polls until the run of the check with key ends, and says
// how it ended. The pane leaves its exit code in a file before it
// closes, so the panes are listed before the file is read.
func (s *Service) awaitCheck(window, key, log string, deadline time.Time) (state string, code int) {
	failures := 0
	for {
		panes, err := s.Checkers.Panes(window)
		if code, ok := readExit(log); ok {
			return checkOutcome(code), code
		}
		if err != nil {
			failures++
		} else {
			failures = 0
		}
		p, open := checkPane(panes, key)
		// A window that keeps failing to list is gone, as when its track
		// ended.
		if (err == nil && !open) || failures >= 3 {
			return CheckGone, 0
		}
		if time.Now().After(deadline) && err == nil {
			if open {
				_ = s.Checkers.StopPane(p)
			}
			return CheckTimedOut, 0
		}
		time.Sleep(checkPoll)
	}
}

func checkOutcome(code int) string {
	if code == 0 {
		return CheckPassed
	}
	return CheckFailed
}

func readExit(log string) (int, bool) {
	b, err := os.ReadFile(checkExit(log))
	if err != nil {
		return 0, false
	}
	code, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		return 1, true
	}
	return code, true
}

// readTail is the last check.TailLines lines of log.
func readTail(log string) ([]string, error) {
	f, err := os.Open(log)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	from := max(0, info.Size()-tailBytes)
	b := make([]byte, info.Size()-from)
	if _, err := f.ReadAt(b, from); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return check.Tail(b, check.TailLines, from > 0), nil
}

func checkPane(panes []tmux.Pane, key string) (tmux.Pane, bool) {
	for _, p := range panes {
		if p.Role == trackwin.RoleCheck && p.Key == key {
			return p, true
		}
	}
	return tmux.Pane{}, false
}

// checkCommand is what a check's pane runs: the repo's setup is waited
// for, then the check, its output shown and kept in log and its exit
// code left beside it. The agent's token stays out. On success the pane
// closes; on a failure it stays open on a shell, showing why.
func (s *Service) checkCommand(id string, c plannedCheck, log string) string {
	exit := checkExit(log)
	run := "code=0\n"
	if c.setup {
		run += "tracks setup --wait || { code=$?; printf '%s\\n' \"The check didn't run: the repo's setup didn't finish.\"; }\n"
	}
	run += "if [ \"$code\" -eq 0 ]; then\n  sh -c " + shellx.Quote(c.command) + "\n  code=$?\nfi\n" +
		"printf '%s\\n' \"$code\" > " + shellx.Quote(exit+".tmp") + "\n"
	inner := "unset " + agents.TokenEnv + "\n" +
		`tmux set-option -p -t "$TMUX_PANE" ` + trackwin.StateOption + " running 2>/dev/null\n" +
		"printf '\\033[1m$ %s\\033[0m\\n' " + shellx.Quote(c.command) + "\n" +
		"{\n" + run + "} 2>&1 | tee " + shellx.Quote(log) + "\n" +
		"code=$(cat " + shellx.Quote(exit+".tmp") + " 2>/dev/null || echo 1)\n" +
		// The failed state goes first: once the exit code is there, the
		// pane may be stopped, and it only runs a shell from here on.
		`[ "$code" -eq 0 ] || tmux set-option -p -t "$TMUX_PANE" ` + trackwin.StateOption + ` "` + CheckFailed + ` $code" 2>/dev/null` + "\n" +
		"mv " + shellx.Quote(exit+".tmp") + " " + shellx.Quote(exit) + " 2>/dev/null || printf '%s\\n' \"$code\" > " + shellx.Quote(exit) + "\n" +
		"[ \"$code\" -eq 0 ] && exit 0\n" +
		"printf '\\nCheck %s failed (exit %s).\\n' " + shellx.Quote(c.Name) + ` "$code"` + "\n" +
		"exec ${SHELL:-bash} -l"
	env := "TRACKS_ID=" + shellx.Quote(id) + " TRACKS_SOCKET_DIR=" + shellx.Quote(s.SocketDir)
	if s.BinDir != "" {
		env += " PATH=" + shellx.Quote(s.BinDir) + `:"$PATH"`
	}
	return env + " sh -c " + shellx.Quote(inner)
}
