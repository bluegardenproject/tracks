package rpc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"time"

	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/tracks"
)

// ErrNotRunning means no daemon listens on the socket.
var ErrNotRunning = errors.New("the daemon isn't running")

// Client calls the daemon listening on Socket.
type Client struct {
	Socket string
	// Token is the agent token every call carries, "" for none.
	Token string
}

// dialTimeout bounds connecting: the daemon is local, so a slow dial is
// a daemon that is stuck.
const dialTimeout = time.Second

// Call sends method with params, gives each progress line to progress
// and decodes the result into result. Either may be nil. Cancelling ctx
// hangs up; the daemon goes on with the work.
func (c Client) Call(ctx context.Context, method string, params, result any, progress func(string)) error {
	d := net.Dialer{Timeout: dialTimeout}
	conn, err := d.DialContext(ctx, "unix", c.Socket)
	if errors.Is(err, os.ErrPermission) {
		// Not ErrNotRunning: starting a daemon wouldn't help, and the
		// usual cause is an agent's sandbox, not a missing daemon.
		return fmt.Errorf("can't reach the daemon on %s, a sandbox may be blocking it: %v", c.Socket, err)
	}
	if err != nil {
		return fmt.Errorf("%w: %v", ErrNotRunning, err)
	}
	defer conn.Close()
	defer context.AfterFunc(ctx, func() { conn.Close() })()

	req := Request{Method: method, Token: c.Token}
	if params != nil {
		if req.Params, err = json.Marshal(params); err != nil {
			return err
		}
	}
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return fmt.Errorf("send %s to the daemon: %w", method, err)
	}
	dec := json.NewDecoder(conn)
	for {
		var r Reply
		if err := dec.Decode(&r); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("read the daemon's answer to %s: %w", method, err)
		}
		if !r.Last() {
			if progress != nil {
				progress(r.Progress)
			}
			continue
		}
		switch {
		case r.Error != "" && r.Problem:
			return tracks.Problem(r.Error)
		case r.Error != "":
			return errors.New(r.Error)
		case result != nil && len(r.Result) > 0:
			return json.Unmarshal(r.Result, result)
		}
		return nil
	}
}

// Agent is the track of the agent whose token c carries.
func (c Client) Agent(ctx context.Context) (string, error) {
	var r AgentResult
	return r.ID, c.Call(ctx, Agent, nil, &r, nil)
}

func (c Client) Ping(ctx context.Context) (PingResult, error) {
	var r PingResult
	return r, c.Call(ctx, Ping, nil, &r, nil)
}

func (c Client) Shutdown(ctx context.Context) error { return c.Call(ctx, Shutdown, nil, nil, nil) }

func (c Client) Create(ctx context.Context, p CreateParams, progress func(string)) (CreateResult, error) {
	var r CreateResult
	return r, c.Call(ctx, Create, p, &r, progress)
}

func (c Client) List(ctx context.Context) ([]tracks.Listed, error) {
	var r ListResult
	return r.Tracks, c.Call(ctx, List, nil, &r, nil)
}

// Station is Station's list and the filter it's under.
func (c Client) Station(ctx context.Context) ([]tracks.Listed, track.Filter, error) {
	var r ListResult
	err := c.Call(ctx, List, ListParams{Station: true}, &r, nil)
	return r.Tracks, r.Filter, err
}

// Filter is Station's filter.
func (c Client) Filter(ctx context.Context) (track.Filter, error) {
	var r FilterResult
	return r.Filter, c.Call(ctx, Filter, FilterParams{}, &r, nil)
}

// SetFilter puts Station under f; the zero Filter clears it.
func (c Client) SetFilter(ctx context.Context, f track.Filter) error {
	return c.Call(ctx, Filter, FilterParams{Set: &f}, nil, nil)
}

// Unfold shows track id's side tracks in Station unfolded, or folds
// them again.
func (c Client) Unfold(ctx context.Context, id string, unfolded bool) error {
	return c.Call(ctx, Unfold, UnfoldParams{ID: id, Unfolded: unfolded}, nil, nil)
}

func (c Client) Unarchive(ctx context.Context, id string) error {
	return c.Call(ctx, Unarchive, UnarchiveParams{ID: id}, nil, nil)
}

// Watch calls changed once connected and after each change to the
// tracks, until ctx ends or the daemon hangs up.
func (c Client) Watch(ctx context.Context, changed func()) error {
	return c.Call(ctx, Watch, nil, nil, func(string) { changed() })
}

func (c Client) End(ctx context.Context, id string) error {
	return c.Call(ctx, End, EndParams{ID: id}, nil, nil)
}

// Report says what happened to a track and returns any relay pointer.
func (c Client) Report(ctx context.Context, p ReportParams) (ReportResult, error) {
	var r ReportResult
	return r, c.Call(ctx, Report, p, &r, nil)
}

// Resume returns the worktrees it couldn't find instead of resuming,
// unless p.Recreate.
func (c Client) Resume(ctx context.Context, p ResumeParams, progress func(string)) (ResumeResult, error) {
	var r ResumeResult
	return r, c.Call(ctx, Resume, p, &r, progress)
}

// FastReview opens a Review track on the pull request at p.URL, in
// the background.
func (c Client) FastReview(ctx context.Context, p FastReviewParams, progress func(string)) (CreateResult, error) {
	var r CreateResult
	return r, c.Call(ctx, FastReview, p, &r, progress)
}

// Promote makes an Ask or Plan track a Work track with its own
// worktrees.
func (c Client) Promote(ctx context.Context, p PromoteParams, progress func(string)) (CreateResult, error) {
	var r CreateResult
	return r, c.Call(ctx, Promote, p, &r, progress)
}

// Restart starts an open track's agent again, once it exited.
func (c Client) Restart(ctx context.Context, p RestartParams, progress func(string)) (CreateResult, error) {
	var r CreateResult
	return r, c.Call(ctx, Restart, p, &r, progress)
}

// Draft is the request a draft keeps, to start it again.
func (c Client) Draft(ctx context.Context, id string) (tracks.Request, error) {
	var r tracks.Request
	return r, c.Call(ctx, Draft, DraftParams{ID: id}, &r, nil)
}

// DiscardDraft deletes a draft.
func (c Client) DiscardDraft(ctx context.Context, id string) error {
	return c.Call(ctx, DiscardDraft, DraftParams{ID: id}, nil, nil)
}

// Interrupted are the tracks whose windows closed with Tracks, oldest
// first.
func (c Client) Interrupted(ctx context.Context) ([]track.Track, error) {
	var r []track.Track
	return r, c.Call(ctx, Interrupted, nil, &r, nil)
}

// Reopen resumes the interrupted tracks and says how each went.
func (c Client) Reopen(ctx context.Context, progress func(string)) ([]tracks.Reopening, error) {
	var r []tracks.Reopening
	return r, c.Call(ctx, Reopen, nil, &r, progress)
}

// AddRepo gives a work track a worktree of another repo.
func (c Client) AddRepo(ctx context.Context, p AddRepoParams, progress func(string)) (AddRepoResult, error) {
	var r AddRepoResult
	return r, c.Call(ctx, AddRepo, p, &r, progress)
}

// Archive returns the work that would be lost instead of archiving the
// track, when there's some and not p.Force.
func (c Client) Archive(ctx context.Context, p ArchiveParams) ([]string, error) {
	var r LostResult
	return r.Lost, c.Call(ctx, Archive, p, &r, nil)
}

// Derail returns the work that would be lost instead of deleting the
// track, when p.Check or there's some and not p.Force.
func (c Client) Derail(ctx context.Context, p DerailParams) ([]string, error) {
	var r LostResult
	return r.Lost, c.Call(ctx, Derail, p, &r, nil)
}

// Setup starts track p.ID's setups, or waits for them, and returns
// their states.
func (c Client) Setup(ctx context.Context, p SetupParams) ([]tracks.SetupRepo, error) {
	var r SetupResult
	return r.Repos, c.Call(ctx, Setup, p, &r, nil)
}

// SetupDone records that a repo's setup succeeded.
func (c Client) SetupDone(ctx context.Context, p SetupDoneParams) error {
	return c.Call(ctx, SetupDone, p, nil, nil)
}

// Check runs track p.ID's checks named in p, waits for them and returns
// how each went.
func (c Client) Check(ctx context.Context, p CheckParams) ([]tracks.CheckResult, error) {
	var r CheckResult
	return r.Results, c.Call(ctx, Check, p, &r, nil)
}

// Checks lists track id's checks.
func (c Client) Checks(ctx context.Context, id string) ([]tracks.RepoCheck, error) {
	return c.ChecksIn(ctx, id, "")
}

// ChecksIn lists the checks of track id's repo, any way the repo is
// named; all of the track's for none.
func (c Client) ChecksIn(ctx context.Context, id, repo string) ([]tracks.RepoCheck, error) {
	var r ChecksResult
	return r.Checks, c.Call(ctx, Checks, ChecksParams{ID: id, Repo: repo}, &r, nil)
}

// Up starts some of a track's dev servers, or all of them, and returns
// their states.
func (c Client) Up(ctx context.Context, p ServersParams) ([]tracks.Server, error) {
	var r ServersResult
	return r.Servers, c.Call(ctx, Up, p, &r, nil)
}

// Review starts a track's reviewer on p's diff and waits for its
// report, which can take minutes.
func (c Client) Review(ctx context.Context, p tracks.ReviewRequest, progress func(string)) (string, error) {
	var r ReviewResult
	return r.Report, c.Call(ctx, Review, p, &r, progress)
}

// ReviewWait waits for the report of track id's running review, or
// its answer to the last question.
func (c Client) ReviewWait(ctx context.Context, id, to string, progress func(string)) (string, error) {
	var r ReviewResult
	return r.Report, c.Call(ctx, ReviewWait, ReviewIDParams{ID: id, To: to}, &r, progress)
}

// ReviewOwner is the Code owner of the repo of dir, a worktree of track
// id, "" for none.
func (c Client) ReviewOwner(ctx context.Context, id, dir string) (string, error) {
	var r ReviewOwnerResult
	return r.Owner, c.Call(ctx, ReviewOwner, ReviewOwnerParams{ID: id, Dir: dir}, &r, nil)
}

// ReviewAsk asks track id's reviewer question and waits for its
// answer.
func (c Client) ReviewAsk(ctx context.Context, id, to, question string, progress func(string)) (string, error) {
	var r ReviewResult
	return r.Report, c.Call(ctx, ReviewAsk, ReviewAskParams{ID: id, To: to, Question: question}, &r, progress)
}

// ReviewReply hands the daemon a reply of a track's reviewer.
func (c Client) ReviewReply(ctx context.Context, p ReviewReplyParams) error {
	return c.Call(ctx, ReviewReply, p, nil, nil)
}

// Down stops some of a track's dev servers, or all of them.
func (c Client) Down(ctx context.Context, p ServersParams) ([]tracks.Server, error) {
	var r ServersResult
	return r.Servers, c.Call(ctx, Down, p, &r, nil)
}

// Logs is a dev server's last output.
func (c Client) Logs(ctx context.Context, p LogsParams) (string, error) {
	var r LogsResult
	return r.Text, c.Call(ctx, Logs, p, &r, nil)
}

// Servers lists track id's servers, or every open track's for "".
func (c Client) Servers(ctx context.Context, id string) ([]tracks.Server, error) {
	var r ServersResult
	return r.Servers, c.Call(ctx, Servers, ListServersParams{ID: id}, &r, nil)
}

// Proxy returns the proxy's output ports and, fresh, the servers they
// can forward to; else the daemon's last view of the ports.
func (c Client) Proxy(ctx context.Context, fresh bool) (tracks.ProxyView, error) {
	var v tracks.ProxyView
	return v, c.Call(ctx, Proxy, ProxyParams{Cached: !fresh}, &v, nil)
}

// AddProxyPort adds an output port, without an input.
func (c Client) AddProxyPort(ctx context.Context, port int) (tracks.ProxyView, error) {
	var v tracks.ProxyView
	return v, c.Call(ctx, ProxyAdd, ProxyPortParams{Port: port}, &v, nil)
}

// RemoveProxyPort removes an output port.
func (c Client) RemoveProxyPort(ctx context.Context, port int) (tracks.ProxyView, error) {
	var v tracks.ProxyView
	return v, c.Call(ctx, ProxyRemove, ProxyPortParams{Port: port}, &v, nil)
}

// SetProxyInput makes an output port forward to in.
func (c Client) SetProxyInput(ctx context.Context, port int, in store.ProxyInput) (tracks.ProxyView, error) {
	var v tracks.ProxyView
	return v, c.Call(ctx, ProxyInput, ProxyPortParams{Port: port, Input: in}, &v, nil)
}

// ReportExit tells the daemon how a setup or dev server ended.
func (c Client) ReportExit(ctx context.Context, p ReportExitParams) error {
	return c.Call(ctx, ReportExit, p, nil, nil)
}

// SetTitle renames track id to title.
func (c Client) SetTitle(ctx context.Context, id, title string) error {
	return c.Call(ctx, SetTitle, SetTitleParams{ID: id, Title: title}, nil, nil)
}

// Action runs action in track id and returns the track's name.
func (c Client) Action(ctx context.Context, id, action string) (string, error) {
	var r ActionResult
	err := c.Call(ctx, Action, ActionParams{ID: id, Action: action}, &r, nil)
	return r.Name, err
}

// DismissFailures clears track id's server and setup errors.
func (c Client) DismissFailures(ctx context.Context, id string) error {
	return c.Call(ctx, DismissFailures, DismissParams{ID: id}, nil, nil)
}

// PRComment posts a watermarked top-level comment on the pull request
// at prURL and returns the comment's URL.
func (c Client) PRComment(ctx context.Context, prURL, body string) (string, error) {
	var r PRCommentResult
	err := c.Call(ctx, PRComment, PRCommentParams{URL: prURL, Body: body}, &r, nil)
	return r.URL, err
}

// PRReply posts a watermarked reply on a pull request review thread,
// resolving it when resolve is true, and returns the reply's URL.
func (c Client) PRReply(ctx context.Context, threadID, body string, resolve bool) (string, error) {
	var r PRCommentResult
	err := c.Call(ctx, PRReply, PRReplyParams{ThreadID: threadID, Body: body, Resolve: resolve}, &r, nil)
	return r.URL, err
}

// PRAttach attaches the pull request at prURL to track id for read-only
// monitoring and returns a summary message.
func (c Client) PRAttach(ctx context.Context, id, prURL string) (string, error) {
	var r PRAttachResult
	err := c.Call(ctx, PRAttach, PRAttachParams{ID: id, URL: prURL}, &r, nil)
	return r.Message, err
}

// PRDetach detaches the attached pull request at prURL from track id
// and returns a summary message.
func (c Client) PRDetach(ctx context.Context, id, prURL string) (string, error) {
	var r PRAttachResult
	err := c.Call(ctx, PRDetach, PRAttachParams{ID: id, URL: prURL}, &r, nil)
	return r.Message, err
}
