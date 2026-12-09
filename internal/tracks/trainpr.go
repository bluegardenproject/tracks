package tracks

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/bluegardenproject/tracks/internal/git"
	"github.com/bluegardenproject/tracks/internal/gitgate"
	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/workspace"
)

// A train started with a pull request runs in a detached worktree of its
// repo at the PR's head, in a folder of its own train folder:
// trains/<handle>/code/<repo>. The train folder holds where it is
// (code.json), so whatever removes the folder removes the worktree first.

const trainCodeFile = "code.json"

// trainCode is a train's pull request worktree, as its folder records it.
type trainCode struct {
	// Repo is the repo's primary checkout, Dir the worktree.
	Repo string `json:"repo"`
	Dir  string `json:"dir"`
	PR   string `json:"pr"`
	Base string `json:"base"`
}

// trainPR is what StartTrain resolves of a pull request before it
// changes anything.
type trainPR struct {
	PR   track.PR
	Repo store.Repo
	Base string
}

// resolveTrainPR reads link as a pull request, finds its repo on the
// Repositories tab, and asks GitHub for its base branch. A repo that
// isn't on the tab, or a pull request GitHub doesn't answer for, stops
// the train: it would not see the code it was asked about.
func (s *Service) resolveTrainPR(ctx context.Context, link string) (trainPR, error) {
	pr, ok := track.ParsePR(link)
	if !ok {
		return trainPR{}, Problem(fmt.Sprintf("%q isn't a GitHub pull request link, such as https://github.com/owner/repo/pull/123.", link))
	}
	repo, err := s.repoByOrigin(ctx, pr.Repo)
	if err != nil {
		return trainPR{}, err
	}
	if s.GitHub == nil {
		return trainPR{}, Problem("GitHub isn't available, so the pull request can't be read.")
	}
	base, err := s.GitHub.PRBase(ctx, pr)
	if err != nil {
		return trainPR{}, Problem(fmt.Sprintf("Can't read %s from GitHub: %v.", pr.URL, err))
	}
	return trainPR{PR: pr, Repo: repo, Base: base}, nil
}

// folderName is name made safe to be a folder's.
func folderName(name string) string {
	var b strings.Builder
	for _, r := range name {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	if out := strings.Trim(b.String(), "."); out != "" {
		return out
	}
	return "repo"
}

// addTrainCode makes the worktree of pr in the train folder dir and
// records it there before it exists, so a start that fails halfway is
// cleaned up with the folder. It returns the worktree.
func (s *Service) addTrainCode(ctx context.Context, dir string, p trainPR, progress func(string)) (string, error) {
	code := trainCode{Repo: p.Repo.Path, Dir: filepath.Join(dir, "code", folderName(p.Repo.Name)), PR: p.PR.URL, Base: p.Base}
	b, err := json.Marshal(code)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(code.Dir), 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, trainCodeFile), b, 0o600); err != nil {
		return "", err
	}
	checkout := s.CheckoutPR
	if checkout == nil {
		checkout = workspace.AddPRCheckout
	}
	if err := checkout(ctx, code.Repo, code.Dir, p.PR.Number, p.Base, progress); err != nil {
		return "", Problem(fmt.Sprintf("Can't check out %s: %v.", p.PR.URL, err))
	}
	return code.Dir, nil
}

// removeTrainFolder removes a train's folder, its pull request worktree
// first when it has one. The folder goes whatever git says of the
// worktree; the entry git keeps of it is pruned the next time a train
// starts on that repo.
func (s *Service) removeTrainFolder(ctx context.Context, dir string) error {
	var code trainCode
	if b, err := os.ReadFile(filepath.Join(dir, trainCodeFile)); err == nil && json.Unmarshal(b, &code) == nil &&
		code.Repo != "" && code.Dir != "" && filepath.Dir(filepath.Dir(code.Dir)) == filepath.Clean(dir) {
		_ = workspace.RemovePRCheckout(context.WithoutCancel(ctx), code.Repo, code.Dir)
	}
	return os.RemoveAll(dir)
}

// gitRepos are the GitHub repos a train's gh commands may name: the pull
// request's, and the origin of each of the track's repos.
func gitRepos(ctx context.Context, t track.Track, pr *trainPR) []string {
	var out []string
	add := func(r string) {
		if r == "" {
			return
		}
		for _, have := range out {
			if strings.EqualFold(have, r) {
				return
			}
		}
		out = append(out, r)
	}
	if pr != nil {
		add(pr.PR.Repo)
	}
	for _, r := range t.Repos {
		if r.Path == "" {
			continue
		}
		if origin, err := git.NewPrimaryRepoClient(r.Path).Origin(ctx); err == nil {
			add(githubRepo(origin))
		}
	}
	return out
}

// checkGitVersion refuses a train with git when the git on the machine
// is too old for the gate's environment.
func (s *Service) checkGitVersion(ctx context.Context) error {
	var out string
	if s.GitVersion != nil {
		v, err := s.GitVersion(ctx)
		if err != nil {
			return Problem(fmt.Sprintf("Can't run git: %v.", err))
		}
		out = v
	} else {
		b, err := exec.CommandContext(ctx, "git", "--version").Output()
		if err != nil {
			return Problem(fmt.Sprintf("Can't run git: %v.", err))
		}
		out = string(b)
	}
	if err := gitgate.CheckVersion(out); err != nil {
		return Problem(err.Error() + ".")
	}
	return nil
}

// trainPRPrompt tells a train started with a pull request where it is
// and what to look at: the link as data, and where the change is.
func trainPRPrompt(p trainPR, level string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Pull request (data): %s\n", p.PR.URL)
	fmt.Fprintf(&b, "Your working directory is a checkout of its head (HEAD), in %s; its base branch, origin/%s, is fetched.", p.Repo.Name, p.Base)
	if level != "" {
		fmt.Fprintf(&b, " The change is what `git diff origin/%s...HEAD` shows.", p.Base)
	}
	switch level {
	case gitgate.Read:
		b.WriteString("\nYou may run read-only git commands, one plain command at a time (no pipes, redirects or substitutions); a refused command's reason says what to do instead.")
	case gitgate.PR:
		b.WriteString("\nYou may run read-only git commands and GitHub's pull request reads (gh pr view, gh pr diff, gh pr checks, gh api GET), one plain command at a time (no pipes, redirects or substitutions); a refused command's reason says what to do instead.")
	}
	return b.String()
}
