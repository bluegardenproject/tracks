package tracks

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/check"
	"github.com/bluegardenproject/tracks/internal/repos"
	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/tmux"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/trackwin"
)

// CheckPanes runs the repos' checks in panes of the track windows.
type CheckPanes interface {
	Panes(window string) ([]tmux.Pane, error)
	AddCheck(window, dir string, p trackwin.Process, key string) error
	// StopPane ends what runs in p, its whole process group, and closes
	// it.
	StopPane(p tmux.Pane) error
}

// RepoCheck is one of a track's checks: a check of one of its repos.
type RepoCheck struct {
	Repo      string `json:"repo"`
	Name      string `json:"name"`
	Command   string `json:"command"`
	TakesArgs bool   `json:"takes_args,omitempty"`
	// repoID, worktree and setup are for running it: the repo, the
	// worktree it runs in, and whether the repo has a setup to wait for.
	repoID   int64
	worktree string
	setup    bool
}

func (c RepoCheck) check() check.Check { return check.Check{Name: c.Name, Command: c.Command} }

// key names c among its track's checks, as its pane's @tracks_key.
func (c RepoCheck) key() string { return c.Repo + "/" + c.Name }

// States of a check's run.
const (
	CheckPassed   = "passed"
	CheckFailed   = "failed"
	CheckTimedOut = "timed out"
	// CheckGone means its pane closed before it finished, as the user
	// closing it does.
	CheckGone = "stopped"
)

// CheckResult is how a run of a check went.
type CheckResult struct {
	Repo string `json:"repo"`
	Name string `json:"name"`
	// Command is what ran: the check's command with its arguments.
	Command string `json:"command"`
	State   string `json:"state"`
	Code    int    `json:"code"`
	// Joined says the run was already under way, started by an earlier
	// call; this one waited for it.
	Joined bool          `json:"joined,omitempty"`
	Took   time.Duration `json:"took"`
	// Tail is the output's last lines, Log the file holding all of it.
	Tail []string `json:"tail,omitempty"`
	Log  string   `json:"log"`
}

// Checks are track id's checks, in their repos' order and then their
// own.
func (s *Service) Checks(ctx context.Context, id string) ([]RepoCheck, error) {
	t, err := s.Store.Track(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, Problem("That track is gone.")
	} else if err != nil {
		return nil, err
	}
	if p := checkKindProblem(t); p != "" {
		return nil, Problem(p)
	}
	return s.checksOf(ctx, t)
}

// RunChecks runs track id's check name with args, in each of its repos
// that has one, or every check in their order for no name; repo, when
// set, narrows to that repo. Each runs in a pane of the track's window,
// one after the other, and RunChecks waits for each. A check already
// running with the same arguments is waited for instead of run again.
// When ctx ends, the check under way runs on and the rest don't start.
func (s *Service) RunChecks(ctx context.Context, id, name, repo string, args []string) ([]CheckResult, error) {
	if s.Checkers == nil {
		return nil, errors.New("checks need tmux")
	}
	all, err := s.Checks(ctx, id)
	if err != nil {
		return nil, err
	}
	if repo, err = s.checkRepo(ctx, id, repo); err != nil {
		return nil, err
	}
	runs, err := planChecks(all, name, repo, args)
	if err != nil {
		return nil, err
	}
	window, err := s.windowOf(id)
	if err != nil {
		return nil, err
	}
	several := severalRepos(all)
	var out []CheckResult
	for _, r := range runs {
		res, err := s.runCheck(ctx, id, window, r, several)
		if err != nil {
			return out, err
		}
		out = append(out, res)
	}
	return out, nil
}

// ChecksIn are track id's checks in its repo ref names, in any way
// resolveRepo takes; all of them for no ref.
func (s *Service) ChecksIn(ctx context.Context, id, ref string) ([]RepoCheck, error) {
	all, err := s.Checks(ctx, id)
	if err != nil || ref == "" {
		return all, err
	}
	repo, err := s.checkRepo(ctx, id, ref)
	if err != nil {
		return nil, err
	}
	all = slices.DeleteFunc(all, func(c RepoCheck) bool { return c.Repo != repo })
	if len(all) == 0 {
		return nil, Problem(fmt.Sprintf("This track has no checks in a repo named %s.", ref))
	}
	return all, nil
}

// checkRepo is the name of the repo of track id that ref names, in any
// way resolveRepo takes; a ref that names none of them is left as it is,
// for the check's own message.
func (s *Service) checkRepo(ctx context.Context, id, ref string) (string, error) {
	if ref == "" {
		return "", nil
	}
	t, err := s.Store.Track(ctx, id)
	if err != nil {
		return "", err
	}
	in := make([]store.Repo, len(t.Repos))
	for i, r := range t.Repos {
		in[i] = store.Repo{ID: r.RepoID, Name: r.Name, Path: r.Path}
	}
	r, err := resolveRepo(ctx, in, ref)
	var missing *repos.NotFoundError
	if errors.As(err, &missing) {
		return ref, nil
	}
	return r.Name, err
}

// checksOf are t's checks: those of its repos that have a worktree. It's
// where checks are read, so a repo's config file can add its own here
// later (docs/design/backends.md).
func (s *Service) checksOf(ctx context.Context, t track.Track) ([]RepoCheck, error) {
	configs, err := s.repoConfigs(ctx)
	if err != nil {
		return nil, err
	}
	var out []RepoCheck
	for _, r := range t.Repos {
		c, ok := configs[r.RepoID]
		if !ok || r.Worktree == "" {
			continue
		}
		for _, ch := range c.Checks {
			out = append(out, RepoCheck{Repo: r.Name, Name: ch.Name, Command: ch.Command, TakesArgs: check.TakesArgs(ch.Command),
				repoID: r.RepoID, worktree: r.Worktree, setup: c.Setup != ""})
		}
	}
	return out, nil
}

// checkSpec are the checks t's agent may run, as its prompt names them:
// none for a kind that can't.
func (s *Service) checkSpec(ctx context.Context, t track.Track) []agents.RepoCheck {
	if checkKindProblem(t) != "" {
		return nil
	}
	all, err := s.checksOf(ctx, t)
	if err != nil {
		return nil
	}
	out := make([]agents.RepoCheck, len(all))
	for i, c := range all {
		out[i] = agents.RepoCheck{Repo: c.Repo, Name: c.Name, TakesArgs: c.TakesArgs}
	}
	return out
}

// checkKindProblem says why t's agent can't run checks, "" when it can:
// only Work tracks, main and side, run them.
func checkKindProblem(t track.Track) string {
	switch t.Kind {
	case track.Work:
		return ""
	case track.Review:
		return "Checks don't run in Review tracks: the branch is someone else's, and a check would run their code " +
			"outside the sandbox. Tracks will run them here once it can ask the user first."
	}
	return fmt.Sprintf("Checks run in Work tracks only, and this is %s %s track.", article(string(t.Kind)), t.Kind)
}

// plannedCheck is a check to run, and its command with its arguments.
type plannedCheck struct {
	RepoCheck
	command string
}

// planChecks picks from all the checks to run: those named name, or all
// for none, narrowed to repo when set, each with its command for args.
// Arguments go to a named check only.
func planChecks(all []RepoCheck, name, repo string, args []string) ([]plannedCheck, error) {
	if len(all) == 0 {
		return nil, Problem("This track's repos have no checks. The user adds them in each repo's settings, in the Repositories tab.")
	}
	if name == "" && len(args) > 0 {
		return nil, Problem("Arguments go to one check: name it, as in tracks check <name> -- <args>.")
	}
	var out []plannedCheck
	var inRepo []RepoCheck
	for _, c := range all {
		if repo != "" && c.Repo != repo {
			continue
		}
		inRepo = append(inRepo, c)
		if name != "" && c.Name != name {
			continue
		}
		command, err := check.Expand(c.check(), args)
		if err != nil && severalRepos(all) {
			return nil, Problem(fmt.Sprintf("In repo %s: %v", c.Repo, err))
		} else if err != nil {
			return nil, Problem(err.Error())
		}
		out = append(out, plannedCheck{c, command})
	}
	switch {
	case len(inRepo) == 0:
		return nil, Problem(fmt.Sprintf("This track has no checks in a repo named %s.", repo))
	case len(out) == 0 && repo != "":
		return nil, Problem(fmt.Sprintf("Repo %s has no check %s. Its checks: %s.", repo, name, checkNames(inRepo)))
	case len(out) == 0:
		return nil, Problem(fmt.Sprintf("This track has no check %s. Its checks: %s.", name, checkNames(all)))
	}
	return out, nil
}

// checkNames lists the names of checks once each, in order.
func checkNames(checks []RepoCheck) string {
	var names []string
	seen := map[string]bool{}
	for _, c := range checks {
		if !seen[c.Name] {
			seen[c.Name] = true
			names = append(names, c.Name)
		}
	}
	return strings.Join(names, ", ")
}

// severalRepos reports whether checks come from more than one repo, so
// their panes name the repo too.
func severalRepos(checks []RepoCheck) bool {
	for _, c := range checks {
		if c.Repo != checks[0].Repo {
			return true
		}
	}
	return false
}
