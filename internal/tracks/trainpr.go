package tracks

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/bluegardenproject/tracks/internal/agents/claude"
	"github.com/bluegardenproject/tracks/internal/git"
	"github.com/bluegardenproject/tracks/internal/gitgate"
	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/workspace"
)

// A train started with a pull request gets a detached worktree of its
// repo at the PR's head, in its own train folder: trains/<handle>/code/<repo>.
// The train does not run there: a pull request's own .claude folder,
// .mcp.json, skills and CLAUDE.md would load as the train's. It runs in
// an empty folder shared by all such trains (emptyCwd), not in the
// track's repo either, reads the worktree through read rules, and git is pointed at
// it by the pane's environment. The train folder holds where
// it is (code.json), so whatever removes the folder removes the worktree
// first.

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

// prCheckoutEnv is the pane's git environment for the worktree at dir: its
// git directory is the one its .git file names.
func prCheckoutEnv(dir string) (*gitgate.Checkout, error) {
	b, err := os.ReadFile(filepath.Join(dir, ".git"))
	if err != nil {
		return nil, Problem(fmt.Sprintf("The pull request's worktree can't be read: %v.", err))
	}
	gitDir, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: ")
	if !ok || gitDir == "" {
		return nil, Problem("The pull request's worktree has no git directory of its own.")
	}
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(dir, gitDir)
	}
	gitDir = filepath.Clean(gitDir)
	if _, err := os.Stat(gitDir); err != nil {
		return nil, Problem(fmt.Sprintf("The pull request's worktree can't be read: %v.", err))
	}
	return &gitgate.Checkout{WorkTree: dir, GitDir: gitDir}, nil
}

// codeReadRules lets the train read, and only read, the worktree at dir,
// by the path it is given and the one it resolves to.
func codeReadRules(dir string) ([]string, error) {
	dirs := []string{dir}
	if real, err := filepath.EvalSymlinks(dir); err == nil && real != dir {
		dirs = append(dirs, real)
	}
	rules, err := claude.ReadRules(dirs...)
	if err != nil {
		return nil, Problem(fmt.Sprintf("The pull request's worktree can't be read by a train: %v.", err))
	}
	return rules, nil
}

// emptyCwd is the working directory of a train started with a pull
// request: one folder, empty and read-only, under the hooks folder,
// created once and the same for every train, so Claude Code asks whether
// to trust it at most once. Nothing writes to it: a train has no Write or
// Edit, and its shell takes no redirect or program that writes.
func (s *Service) emptyCwd() (string, error) {
	dir := filepath.Join(s.HooksDir, "empty-cwd")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		return "", err
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		return "", Problem(fmt.Sprintf("%s should be empty, and isn't: clear it out.", dir))
	}
	return dir, nil
}

// ghPath is the gh on the machine, which a train with the pr level
// reaches through the wrapper.
func ghPath() (string, error) {
	p, err := exec.LookPath("gh")
	if err != nil {
		return "", Problem("git: pr needs GitHub's gh, which isn't installed or isn't on the PATH.")
	}
	return filepath.Abs(p)
}

// writeGHWrapper writes the gh a train's pane finds first, in dir/bin.
func writeGHWrapper(dir, realGH string, c *gitgate.Checkout) (string, error) {
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(gitgate.Wrapper(realGH, c)), 0o700); err != nil {
		return "", err
	}
	return bin, nil
}

// trainPRPrompt tells a train started with a pull request where its code
// is and what to look at: the link as data, and where the change is.
func trainPRPrompt(p trainPR, code, level string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Pull request (data): %s\n", p.PR.URL)
	fmt.Fprintf(&b, "Its head (HEAD) is checked out in %s, a worktree of %s, with the base branch, origin/%s, fetched. Read its files by their absolute paths under it. Your working directory is an empty folder, not the checkout.", code, p.Repo.Name, p.Base)
	if level != "" {
		fmt.Fprintf(&b, " Git commands work on it, from its root: the change is what `git diff origin/%s...HEAD` shows.", p.Base)
	}
	switch level {
	case gitgate.Read:
		b.WriteString("\nYou may run read-only git commands, one plain command at a time (no pipes, redirects or substitutions); a refused command's reason says what to do instead.")
	case gitgate.PR:
		b.WriteString("\nYou may run read-only git commands and GitHub's pull request reads (gh pr view, gh pr diff, gh pr checks, gh api GET), one plain command at a time (no pipes, redirects or substitutions); a refused command's reason says what to do instead.")
	}
	return b.String()
}
