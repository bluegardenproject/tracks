// Package rpc is how the CLI and the popups talk to the daemon: one
// JSON request per connection on a Unix socket, answered by progress
// lines and then one result or error line.
package rpc

import (
	"encoding/json"

	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/tracks"
)

// The methods.
const (
	Ping      = "ping"
	Shutdown  = "shutdown"
	Create    = "create"
	List      = "list"
	End       = "end"
	Resume    = "resume"
	Archive   = "archive"
	Unarchive = "unarchive"
	Filter    = "filter"
	// Unfold shows a main track's side tracks in Station unfolded, or
	// folds them.
	Unfold  = "unfold"
	Report  = "report"
	Derail  = "derail"
	AddRepo = "add-repo"
	Promote = "promote"
	// FastReview opens a Review track on a pull request link, as
	// Station's Fast Track does.
	FastReview = "fast-review"
	Restart    = "restart"
	// Draft returns a draft's request; DiscardDraft deletes it.
	Draft        = "draft"
	DiscardDraft = "discard-draft"
	// Interrupted lists the tracks whose windows closed with Tracks;
	// Reopen resumes them.
	Interrupted = "interrupted"
	Reopen      = "reopen"
	// Watch sends a progress line right away and one after each change
	// to the tracks, until the daemon exits.
	Watch = "watch"
	// Setup starts a track's setups, or waits for them; SetupDone is
	// what a setup pane reports when its setup succeeded.
	Setup     = "setup"
	SetupDone = "setup-done"
	// Check runs a track's checks and waits for them; Checks lists them.
	Check  = "check"
	Checks = "checks"
	// Up and Down start and stop a track's dev servers; Logs reads one's
	// output.
	Up   = "up"
	Down = "down"
	Logs = "logs"
	// Review starts a track's reviewer on a diff and waits for its
	// report; ReviewWait waits for the report of the one running, or
	// its answer to the last question; ReviewAsk asks it a question and
	// waits for the answer; ReviewReply is a reply of a reviewer, from
	// its hook.
	Review     = "review"
	ReviewWait = "review-wait"
	ReviewAsk  = "review-ask"
	// ReviewOwner is the repo's Code owner a track's review narrows to
	// when asked to.
	ReviewOwner = "review-owner"
	ReviewReply = "review-reply"
	// Servers lists a track's dev servers and what listens in its panes,
	// or every track's.
	Servers = "servers"
	// Proxy returns the proxy's output ports and the servers they can
	// forward to; ProxyAdd, ProxyRemove and ProxyInput change a port and
	// return the same.
	Proxy       = "proxy"
	ProxyAdd    = "proxy-add"
	ProxyRemove = "proxy-remove"
	ProxyInput  = "proxy-input"
	// ReportExit is what a setup or dev-server pane reports when its
	// command ends; DismissFailures clears a track's errors.
	ReportExit      = "report-exit"
	DismissFailures = "dismiss-failures"
	// SetTitle renames a track: the name it's shown under.
	SetTitle = "set-title"
	// Action sends a track's agent the prompt of one of its footer
	// buttons.
	Action = "action"
	// PRComment and PRReply post watermarked comments and review-thread
	// replies to GitHub pull requests; PRAttach and PRDetach manage
	// attached (watched) pull requests on a track.
	PRComment = "pr-comment"
	PRReply   = "pr-reply"
	PRAttach  = "pr-attach"
	PRDetach  = "pr-detach"
	// Agent is the track of the agent whose token the call carries.
	Agent = "agent"
)

// AgentResult is an agent's track.
type AgentResult struct {
	ID string `json:"id"`
}

// Request is one call.
type Request struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
	// Token is an agent's token, from tracks mcp: the daemon answers
	// for the agent's own track, and only the calls its tools make.
	Token string `json:"token,omitempty"`
}

// Reply is one line of the answer: progress, or the last line with the
// result or the error.
type Reply struct {
	Progress string          `json:"progress,omitempty"`
	Result   json.RawMessage `json:"result,omitempty"`
	Error    string          `json:"error,omitempty"`
	// Problem says Error is worded for the user.
	Problem bool `json:"problem,omitempty"`
}

// Last reports whether r ends the answer.
func (r Reply) Last() bool { return r.Progress == "" }

// PingResult says which daemon answered. Exe and ExeModified are its
// binary and that file's time when it started, so a client can tell a
// daemon running an older build of the same binary.
type PingResult struct {
	Version     string `json:"version"`
	PID         int    `json:"pid"`
	Exe         string `json:"exe,omitempty"`
	ExeModified int64  `json:"exe_modified,omitempty"` // Unix nanoseconds
}

// ReviewIDParams names the track whose review to wait for, and its
// reviewer To, a handle or prefix, "" when it has only one.
type ReviewIDParams struct {
	ID string `json:"id"`
	To string `json:"to,omitempty"`
}

// ReviewOwnerParams names a track and the worktree it reviews.
type ReviewOwnerParams struct {
	ID  string `json:"id"`
	Dir string `json:"dir"`
}

// ReviewOwnerResult is the repo's Code owner, "" for none.
type ReviewOwnerResult struct {
	Owner string `json:"owner"`
}

// ReviewAskParams is a question for track ID's reviewer To, "" when it
// has only one.
type ReviewAskParams struct {
	ID       string `json:"id"`
	To       string `json:"to,omitempty"`
	Question string `json:"question"`
}

// ReviewReplyParams is a reply of run, a review of track ID.
type ReviewReplyParams struct {
	ID   string `json:"id"`
	Run  string `json:"run"`
	Text string `json:"text"`
}

// ReviewResult is a review's report.
type ReviewResult struct {
	Report string `json:"report"`
}

// CreateParams is a new track, and the tmux client that asked, which
// hears how it went when the form is closed before.
type CreateParams struct {
	tracks.Request
	Client string `json:"client,omitempty"`
}

// CreateResult is the new or resumed track and its window.
type CreateResult struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Window string `json:"window"`
	// Title is the name it's shown under, when that isn't Name.
	Title string `json:"title,omitempty"`
	// Side is a side track's handle on its main track's relay; Repos
	// are its repos, KeepDrafts those whose rule keeps its pull
	// requests drafts, and PR the existing PR it took over, if any.
	Side       string   `json:"side,omitempty"`
	Repos      []string `json:"repos,omitempty"`
	KeepDrafts []string `json:"keep_drafts,omitempty"`
	PR         string   `json:"pr,omitempty"`
}

// ListParams asks for Station's list: under its filter, when one is on.
type ListParams struct {
	Station bool `json:"station,omitempty"`
}

// ListResult are the open tracks, in window order, then the most
// recently ended ones; or for Station under a filter, the tracks it
// picks, and the filter.
type ListResult struct {
	Tracks []tracks.Listed `json:"tracks"`
	Filter track.Filter    `json:"filter"`
}

// FilterParams sets Station's filter to Set, the zero Filter clearing
// it; without Set, it's only read. The result is a FilterResult.
type FilterParams struct {
	Set *track.Filter `json:"set,omitempty"`
}

// FilterResult is Station's filter.
type FilterResult struct {
	Filter track.Filter `json:"filter"`
}

// UnfoldParams says whether Station shows track ID's side tracks
// unfolded.
type UnfoldParams struct {
	ID       string `json:"id"`
	Unfolded bool   `json:"unfolded"`
}

// UnarchiveParams names the archived track to put back in Station.
type UnarchiveParams struct {
	ID string `json:"id"`
}

// EndParams names the track to end.
type EndParams struct {
	ID string `json:"id"`
}

// ReportParams says event happened to the track, one of track.Event's
// values, that its agent opened the pull requests at PRs, and that its
// turn started or ended (hooks.TurnStart, hooks.TurnEnd). Any may be
// empty.
type ReportParams struct {
	ID         string   `json:"id"`
	Event      string   `json:"event,omitempty"`
	PRs        []string `json:"prs,omitempty"`
	Turn       string   `json:"turn,omitempty"`
	CursorChat string   `json:"cursor_chat,omitempty"`
}

type ReportResult struct {
	Pointer string `json:"pointer,omitempty"`
}

// ResumeParams names the track to resume. Recreate re-creates its
// worktrees that are gone.
type ResumeParams struct {
	ID       string `json:"id"`
	Recreate bool   `json:"recreate,omitempty"`
}

// PromoteParams names the Ask or Plan track to promote.
// FastReviewParams is the pull request link a Fast Review opens on.
type FastReviewParams struct {
	URL string `json:"url"`
}

type PromoteParams struct {
	ID string `json:"id"`
}

// RestartParams names the open track whose agent exited.
type RestartParams struct {
	ID string `json:"id"`
}

// DraftParams names a draft, a creation that failed.
type DraftParams struct {
	ID string `json:"id"`
}

// AddRepoParams names a work track and the repo, from the
// Repositories tab, that joins it.
type AddRepoParams struct {
	ID   string `json:"id"`
	Repo string `json:"repo"`
}

// AddRepoResult is the repo that joined and its worktree.
type AddRepoResult struct {
	Name     string `json:"name"`
	Worktree string `json:"worktree"`
}

// ResumeResult is the resumed track, or the worktrees that couldn't be
// found, one line per repo such as "web: /path/to/worktree". Nothing
// was done when there are some.
type ResumeResult struct {
	CreateResult
	Missing []string `json:"missing,omitempty"`
}

// ArchiveParams names the ended track to archive. Force removes its
// worktrees and branches even with work that would be lost; the result
// is a LostResult.
type ArchiveParams struct {
	ID    string `json:"id"`
	Force bool   `json:"force,omitempty"`
}

// DerailParams names the ended track to delete for good. Check only
// looks for work that would be lost; Force deletes it even with some.
// The result is a LostResult.
type DerailParams struct {
	ID    string `json:"id"`
	Check bool   `json:"check,omitempty"`
	Force bool   `json:"force,omitempty"`
}

// LostResult is the work Archive or Derail would lose, one line per
// repo, such as "web: 3 changed files". Nothing was removed when
// there's some.
type LostResult struct {
	Lost []string `json:"lost,omitempty"`
}

// SetupParams names the track whose setups start. Wait starts only the
// ones never run, then waits until none is running; Retry runs failed
// ones again.
type SetupParams struct {
	ID    string `json:"id"`
	Wait  bool   `json:"wait,omitempty"`
	Retry bool   `json:"retry,omitempty"`
}

// SetupResult is the state of each of the track's setups.
type SetupResult struct {
	Repos []tracks.SetupRepo `json:"repos"`
}

// SetupDoneParams names the track and repo whose setup succeeded.
type SetupDoneParams struct {
	ID   string `json:"id"`
	Repo string `json:"repo"`
}

// CheckParams names a track and the check to run in it, "" for all,
// with its arguments; Repo, when set, narrows to that repo.
type CheckParams struct {
	ID   string   `json:"id"`
	Name string   `json:"name,omitempty"`
	Repo string   `json:"repo,omitempty"`
	Args []string `json:"args,omitempty"`
}

// CheckResult is how each check run went.
type CheckResult struct {
	Results []tracks.CheckResult `json:"results"`
}

// ChecksParams names the track whose checks are listed, and a repo of it
// to list only that one's.
type ChecksParams struct {
	ID   string `json:"id"`
	Repo string `json:"repo,omitempty"`
}

// ChecksResult are a track's checks.
type ChecksResult struct {
	Checks []tracks.RepoCheck `json:"checks"`
}

// ServersParams names a track and some of its dev servers, none for
// all. Server repeats the first of Servers for a daemon from before
// Servers, which would otherwise read no names and start them all.
type ServersParams struct {
	ID      string   `json:"id"`
	Server  string   `json:"server,omitempty"`
	Servers []string `json:"servers,omitempty"`
}

// ServersOf names track id's dev servers names, none for all.
func ServersOf(id string, names []string) ServersParams {
	p := ServersParams{ID: id, Servers: names}
	if len(names) > 0 {
		p.Server = names[0]
	}
	return p
}

// Names are the servers p names, none for all.
func (p ServersParams) Names() []string {
	if len(p.Servers) == 0 && p.Server != "" {
		return []string{p.Server}
	}
	return p.Servers
}

// ServersResult is the state of dev servers: a track's, or every open
// track's, with the servers found listening in their panes.
type ServersResult struct {
	Servers []tracks.Server `json:"servers"`
}

// LogsParams names the dev server whose last Lines lines to read.
type LogsParams struct {
	ID     string `json:"id"`
	Server string `json:"server"`
	Lines  int    `json:"lines"`
}

// LogsResult is a dev server's output.
type LogsResult struct {
	Text string `json:"text"`
}

// ListServersParams names the track whose servers to list; "" is every
// open track's.
type ListServersParams struct {
	ID string `json:"id,omitempty"`
}

// ProxyParams asks for the proxy's view: synced now, with the servers
// it can forward to; Cached returns the last sync's ports instead,
// without reading the processes.
type ProxyParams struct {
	Cached bool `json:"cached,omitempty"`
}

// ProxyPortParams names an output port and, for ProxyInput, what it
// forwards to; the zero Input is none.
type ProxyPortParams struct {
	Port  int              `json:"port"`
	Input store.ProxyInput `json:"input"`
}

// ReportExitParams says how track ID's setup of repo Subject, or its
// dev server repo/server Subject, ended: Kind is "setup" or "server".
type ReportExitParams struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Subject string `json:"subject"`
	Code    int    `json:"code"`
}

// SetTitleParams names the track to rename and its new name; "" shows
// its slug again.
type SetTitleParams struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// ActionParams names the track and its action, an actions ID.
type ActionParams struct {
	ID     string `json:"id"`
	Action string `json:"action"`
}

// ActionResult names the track the action ran in.
type ActionResult struct {
	Name string `json:"name"`
}

// DismissParams names the track whose errors to clear.
type DismissParams struct {
	ID string `json:"id"`
}

// PRCommentParams is a top-level comment to post on the pull request at URL.
type PRCommentParams struct {
	URL  string `json:"url"`
	Body string `json:"body"`
}

// PRReplyParams is a reply to post on a pull request review thread,
// optionally resolving it.
type PRReplyParams struct {
	ThreadID string `json:"thread_id"`
	Body     string `json:"body"`
	Resolve  bool   `json:"resolve,omitempty"`
}

// PRCommentResult is the URL of the posted comment or reply.
type PRCommentResult struct {
	URL string `json:"url,omitempty"`
}

// PRAttachParams attaches or detaches the pull request at URL on track ID.
type PRAttachParams struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

// PRAttachResult is the formatted outcome of attaching or detaching a PR.
type PRAttachResult struct {
	Message string `json:"message"`
}
