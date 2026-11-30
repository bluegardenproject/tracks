// Package daemon is the Tracks daemon: one per user, started on the Tracks
// tmux server, it creates and ends tracks for the CLI and the popups
// and notices when a track's window closes.
package daemon

import (
	"context"
	"errors"
	"log"
	"net"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/bluegardenproject/tracks/internal/platform"
	"github.com/bluegardenproject/tracks/internal/rpc"
	"github.com/bluegardenproject/tracks/internal/tracks"
)

// ErrRunning means another daemon holds the lock.
var ErrRunning = errors.New("another daemon is running")

// every is how often the windows are checked, pollEvery how often
// GitHub is asked about the tracks' PRs, archiveEvery how often old
// tracks are archived.
const (
	every        = 2 * time.Second
	pollEvery    = time.Minute
	archiveEvery = time.Hour
)

// Config is what the daemon runs with.
type Config struct {
	// stopping closes as the daemon exits, ending the waits for reviews.
	stopping chan struct{}
	Paths    platform.Paths
	Version  string
	Tracks   *tracks.Service
	// Tmux is the Tracks server: the daemon exits once Session is gone
	// or the server restarted, and tells a client how a creation went
	// when its form closed.
	Tmux interface {
		HasSession(name string) bool
		ServerPID() (int, error)
		Tell(client, msg string) error
	}
	Session string
	// UI tells Tracks' UI from agents, for the user's answers to
	// decisions; nil refuses every answer.
	UI UI
	// Home is where the Claude helpers are installed.
	Home string
	Log  *log.Logger
	// Every is how often the windows are checked; 0 is 2 s. PollEvery is
	// how often the PRs are; 0 is a minute.
	Every, PollEvery time.Duration

	proxies *proxies // set by Run
}

// Run serves until ctx ends, a client asks it to shut down or the tmux
// session is gone. Creations under way are finished first.
func Run(ctx context.Context, c Config) error {
	if err := os.MkdirAll(c.Paths.DataDir, 0o700); err != nil {
		return err
	}
	unlock, err := lock(c.Paths.Lock)
	if err != nil {
		return err
	}
	defer unlock()
	// The lock is ours, so a socket that is there was left behind.
	if err := os.Remove(c.Paths.Socket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	ln, err := net.Listen("unix", c.Paths.Socket)
	if err != nil {
		return err
	}
	defer os.Remove(c.Paths.Socket)
	if err := os.Chmod(c.Paths.Socket, 0o600); err != nil {
		ln.Close()
		return err
	}
	c.helpers()
	if names, err := c.Tracks.Interrupt(ctx); err != nil {
		c.Log.Printf("interrupting the tracks without a window: %v", err)
	} else if len(names) > 0 {
		c.Log.Printf("their windows closed with Tracks: %s", strings.Join(names, ", "))
	}

	c.proxies = &proxies{}
	defer c.proxies.p.Close()

	stop := make(chan struct{})
	var once sync.Once
	shutdown := func() { once.Do(func() { close(stop) }) }
	// A review's wait doesn't keep the daemon from exiting, as a
	// creation does: the reviewer runs on, and its report keeps.
	c.stopping = make(chan struct{})
	served := make(chan error, 1)
	go func() { served <- rpc.Serve(context.WithoutCancel(ctx), ln, c.handlers(shutdown)) }()

	interval := c.Every
	if interval == 0 {
		interval = every
	}
	tick := time.NewTicker(interval)
	defer tick.Stop()
	pollInterval := c.PollEvery
	if pollInterval == 0 {
		pollInterval = pollEvery
	}
	polls := time.NewTicker(pollInterval)
	defer polls.Stop()
	pollCtx, cancelPoll := context.WithCancel(ctx)
	prs := &poller{log: c.Log, what: "checking the pull requests"}
	defer prs.wait()
	archives := time.NewTicker(archiveEvery)
	defer archives.Stop()
	archiver := &poller{log: c.Log, what: "archiving old tracks"}
	defer archiver.wait()
	proxier := &poller{log: c.Log, what: "updating the proxy"}
	defer proxier.wait()
	syncProxy := func(ctx context.Context) error {
		_, err := c.syncProxy(ctx, false)
		return err
	}
	defer cancelPoll()

	server, _ := c.Tmux.ServerPID()
	c.Log.Printf("started, pid %d", os.Getpid())
	prs.start(pollCtx, c.pollGitHub)
	archiver.start(pollCtx, c.autoArchive)
	proxier.start(pollCtx, syncProxy)
	reason := ""
	for reason == "" {
		select {
		case <-ctx.Done():
			reason = "stopped"
		case <-stop:
			reason = "asked to shut down"
		case err := <-served:
			return err
		case <-polls.C:
			prs.start(pollCtx, c.pollGitHub)
		case <-archives.C:
			archiver.start(pollCtx, c.autoArchive)
		case <-tick.C:
			if !c.Tmux.HasSession(c.Session) {
				reason = "the tmux session is gone"
			} else if c.restarted(server) {
				// Another daemon interrupts the tracks this one would end.
				reason = "the tmux server restarted"
			} else if err := c.Tracks.Sweep(ctx); err != nil {
				c.Log.Printf("checking the windows: %v", err)
			} else if err := c.Tracks.CheckScreens(ctx); err != nil {
				c.Log.Printf("checking the agents' screens: %v", err)
			} else {
				if err := c.Tracks.SyncInfo(ctx); err != nil {
					c.Log.Printf("showing the tracks' info: %v", err)
				}
				// After the exits, so no pointer goes into the shell an
				// exited agent leaves.
				c.checkExits(ctx)
				if err := c.Tracks.WatchSides(ctx); err != nil {
					c.Log.Printf("telling main tracks about their side tracks: %v", err)
				}
				if err := c.Tracks.Deliver(ctx); err != nil {
					c.Log.Printf("pointing agents to their messages: %v", err)
				}
				if err := c.Tracks.SyncTrains(ctx); err != nil {
					c.Log.Printf("showing the tracks' trains: %v", err)
				}
				if err := c.Tracks.RemindDecisions(ctx); err != nil {
					c.Log.Printf("reminding the user of decisions: %v", err)
				}
				proxier.start(pollCtx, syncProxy)
			}
		}
	}
	c.Log.Printf("exiting: %s", reason)
	close(c.stopping)
	c.Tracks.Changes.Close()
	ln.Close()
	return <-served
}

// pollGitHub asks about the tracks' PRs, then counts the review threads
// waiting on their agents.
func (c Config) pollGitHub(ctx context.Context) error {
	err := c.Tracks.PollPRs(ctx)
	if errors.Is(err, tracks.ErrNoGH) || ctx.Err() != nil {
		return err
	}
	return errors.Join(err, c.Tracks.CountComments(ctx))
}

// restarted reports whether the tmux server isn't the one with pid
// any more, as when Tracks closed and opened again between two checks.
func (c Config) restarted(pid int) bool {
	now, err := c.Tmux.ServerPID()
	return err == nil && pid != 0 && now != pid
}

// checkExits records the agents that exited, logging their codes.
func (c Config) checkExits(ctx context.Context) {
	exits, err := c.Tracks.CheckExits(ctx)
	for _, e := range exits {
		c.Log.Printf("%s's agent exited with code %s", e.Name, e.Code)
	}
	if err != nil {
		c.Log.Printf("checking the agents' exits: %v", err)
	}
}

// lock takes the lock file at path, or fails with ErrRunning while
// another process holds it. Closing the file releases it, so a daemon
// that dies leaves no stale lock.
func lock(path string) (unlock func(), err error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrRunning
		}
		return nil, err
	}
	return func() { f.Close() }, nil
}
