package gitgate

import (
	"strings"
	"testing"
)

func TestGitAllowed(t *testing.T) {
	p := Policy{Level: Read}
	tests := []struct{ in, want string }{
		{"git diff --no-ext-diff --no-textconv origin/main...HEAD", "git diff --no-ext-diff --no-textconv origin/main...HEAD"},
		{"git log --no-textconv -1", "git log --no-ext-diff --no-textconv --no-textconv -1"},
		{"git diff origin/main...HEAD", "git diff --no-ext-diff --no-textconv origin/main...HEAD"},
		{"git diff --stat origin/main...HEAD -- src/a.go", "git diff --no-ext-diff --no-textconv --stat origin/main...HEAD -- src/a.go"},
		{"git  log   -n5 --oneline", "git  log --no-ext-diff --no-textconv   -n5 --oneline"},
		{"git log -5 --format='%H %s' --author=bob", "git log --no-ext-diff --no-textconv -5 --format='%H %s' --author=bob"},
		{"git show 'HEAD^':README.md", "git show --no-ext-diff --no-textconv 'HEAD^':README.md"},
		{"git show HEAD~2 --stat", "git show --no-ext-diff --no-textconv HEAD~2 --stat"},
		{"git diff-tree --no-commit-id --name-only -r HEAD", "git diff-tree --no-ext-diff --no-textconv --no-commit-id --name-only -r HEAD"},
		{"git grep -in 'foo bar' -- src", ""},
		{"git grep -e '-flag' -A3 src", ""},
		{"git blame -L10,20 src/a.go", ""},
		{"git ls-files --others --exclude-standard", ""},
		{"git ls-tree -r --name-only HEAD", ""},
		{"git cat-file -p HEAD:src/a.go", ""},
		{"git rev-parse --short=8 HEAD", ""},
		{"git merge-base origin/main HEAD", ""},
		{"git rev-list --count origin/main..HEAD", ""},
		{"git status --porcelain=v1 -uno", ""},
		{"git log --since='2 weeks ago' -- 'src/*.go'", "git log --no-ext-diff --no-textconv --since='2 weeks ago' -- 'src/*.go'"},
	}
	for _, tt := range tests {
		v := p.Check(tt.in)
		want := tt.want
		if want == "" {
			want = tt.in
		}
		if !v.Allow || v.Command != want {
			t.Errorf("%q: allow %v, command %q, reason %q; want %q", tt.in, v.Allow, v.Command, v.Reason, want)
		}
	}
}

func TestGitRefused(t *testing.T) {
	p := Policy{Level: Read}
	tests := []struct{ name, in, says string }{
		{"empty", "", "empty"},
		{"too long", "git log " + strings.Repeat("a", MaxCommand), "limit"},
		{"semicolon", "git log; echo x", "separator"},
		{"and", "git log && git push", "&&"},
		{"background", "git log &", "&&"},
		{"pipe", "git log | head", "pipe"},
		{"redirect out", "git log > /tmp/x", "redirect"},
		{"redirect in", "git log < x", "redirect"},
		{"stderr", "git log 2>&1", "redirect"},
		{"substitution", "git log $(id)", "expansion"},
		{"backtick", "git log `id`", "substitution"},
		{"escape", `git log a\ b`, "escape"},
		{"double quotes", `git log "a"`, "double quotes"},
		{"glob", "git ls-files *.go", "glob"},
		{"question", "git ls-files a?", "glob"},
		{"brackets", "git ls-files a[b]", "glob"},
		{"braces", "git log HEAD@{1}", "brace"},
		{"caret", "git log HEAD^", "pattern"},
		{"bang", "git log !x", "history"},
		{"comment", "git log #x", "comment"},
		{"newline", "git log\necho x", "line break"},
		{"newline quoted", "git log 'a\nb'", "line break"},
		{"tab", "git log\t-1", "tab"},
		{"unclosed quote", "git log 'a", "never closed"},
		{"tilde word", "git log ~/x", "home folder"},
		{"tilde after at", "git log @~2", "home folder"},
		{"tilde after equals", "git log --since=~", "home folder"},
		{"equals word", "git log =ls", "start with ="},
		{"non-ascii", "git log é", "unquoted"},
		{"env prefix", "GIT_DIR=/x git log", "may run git"},
		{"env command", "env GIT_DIR=/x git log", "env is denied"},
		{"path to git", "/usr/bin/git log", "may run git"},
		{"other program", "cat /etc/passwd", "cat is denied"},
		{"just git", "git", "subcommand"},
		{"-c", "git -c core.pager=sh log", "before the subcommand"},
		{"-C", "git -C /tmp log", "before the subcommand"},
		{"--git-dir", "git --git-dir=/x log", "before the subcommand"},
		{"--exec-path", "git --exec-path=/x log", "before the subcommand"},
		{"--paginate", "git --paginate log", "before the subcommand"},
		{"fetch", "git fetch origin", "fetch is denied"},
		{"checkout", "git checkout main", "checkout is denied"},
		{"reset", "git reset --hard", "reset is denied"},
		{"commit", "git commit -m x", "commit is denied"},
		{"push", "git push", "push is denied"},
		{"config", "git config core.pager sh", "config is denied"},
		{"branch", "git branch -D x", "branch is denied"},
		{"archive", "git archive HEAD -o x", "archive is denied"},
		{"difftool", "git difftool", "difftool is denied"},
		{"clean", "git clean -d", "clean is denied"},
		{"worktree", "git worktree add x", "worktree is denied"},
		{"an alias", "git lg", "lg is denied"},
		{"ext-diff", "git diff --ext-diff", "isn't on the list"},
		{"ext-diff abbreviated", "git diff --ext", "isn't on the list"},
		{"ext-diff abbreviated more", "git diff --ext-d", "isn't on the list"},
		{"textconv", "git diff --textconv", "isn't on the list"},
		{"textconv on cat-file", "git cat-file --textconv HEAD:a", "isn't on the list"},
		{"filters on cat-file", "git cat-file --filters HEAD:a", "isn't on the list"},
		{"output", "git diff --output=/tmp/x", "isn't on the list"},
		{"output abbreviated", "git diff --out=/tmp/x", "isn't on the list"},
		{"output on log", "git log --output=/tmp/x", "isn't on the list"},
		{"upload-pack", "git log --upload-pack=x", "isn't on the list"},
		{"exec", "git log --exec=x", "isn't on the list"},
		{"no-index", "git diff --no-index a b", "isn't on the list"},
		{"grep pager", "git grep -O x", "isn't on the list"},
		{"grep pager long", "git grep --open-files-in-pager=x foo", "isn't on the list"},
		{"grep pattern file", "git grep -f x", "isn't on the list"},
		{"grep no-index", "git grep --no-index foo", "isn't on the list"},
		{"blame contents", "git blame --contents /etc/passwd a", "isn't on the list"},
		{"blame ignore revs", "git blame --ignore-revs-file=/x a", "isn't on the list"},
		{"ls-files exclude-from", "git ls-files --exclude-from=/x", "isn't on the list"},
		{"ls-files -x", "git ls-files -x a", "isn't on the list"},
		{"show-signature", "git log --show-signature", "isn't on the list"},
		{"recurse", "git grep --recurse-submodules foo", "isn't on the list"},
		{"cat-file batch", "git cat-file --batch", "isn't on the list"},
		{"flag with a value", "git log --oneline=x", "takes no value"},
		{"flag without its value", "git log --max-count", "needs its value attached"},
		{"short without number", "git log -n", "needs a number"},
		{"short cluster with value", "git grep -ie foo", "letters together"},
		{"stdin", "git log -", "standard input"},
		{"-e without word", "git grep -e", "needs a value"},
		{"absolute path", "git diff /etc/passwd /etc/hosts", "outside the working directory"},
		{"absolute after --", "git diff -- /etc/passwd /etc/hosts", "outside the working directory"},
		{"going up", "git diff ../a ../b", "outside the working directory"},
		{"quoted absolute", "git ls-files '/etc'", "outside the working directory"},
		{"relative flag up", "git diff --relative=../x", "outside the working directory"},
		{"-L file up", "git log -L1,2:../x", "outside the working directory"},
		{"-L func abs", "git log -L:main:/etc/passwd", "outside the working directory"},
		{"-L func up", "git log -L:main:../secret", "outside the working directory"},
		{"gh without pr", "gh pr view 1", "git: read, not git: pr"},
		{"equals after an empty quote", "git diff -a ''=gpg f.txt", "can't start with ="},
		{"equals after two empty quotes", "git diff -a ''''=gpg f.txt", "can't start with ="},
		{"signature placeholder", "git rev-list --format=%GG HEAD", "%G placeholder"},
		{"signature placeholder in pretty", "git log '--pretty=format:%G? %GS'", "%G placeholder"},
		{"signature key placeholder", "git show --format=%GK", "%G placeholder"},
		{"signature placeholder, plus modifier", "git log --format=%+GG", "%G placeholder"},
		{"signature placeholder, space modifier", "git log '--pretty=format:% GK'", "%G placeholder"},
		{"signature placeholder, minus modifier", "git show '--format=x%-GS'", "%G placeholder"},
		{"signature placeholder, tformat", "git log --pretty=tformat:%GG", "%G placeholder"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := p.Check(tt.in)
			if v.Allow || v.Command != "" {
				t.Fatalf("%q allowed as %q", tt.in, v.Command)
			}
			if !strings.Contains(v.Reason, tt.says) {
				t.Errorf("%q: reason %q doesn't say %q", tt.in, v.Reason, tt.says)
			}
		})
	}
}

func TestNoLevelNoShell(t *testing.T) {
	for _, level := range []string{"", "write"} {
		if v := (Policy{Level: level}).Check("git log"); v.Allow || !strings.Contains(v.Reason, "no shell") {
			t.Errorf("level %q: %+v", level, v)
		}
	}
}

func TestGHAllowed(t *testing.T) {
	p := Policy{Level: PR, Repos: []string{"Acme/Widgets"}}
	for _, in := range []string{
		"gh pr view 12",
		"gh pr view https://github.com/acme/widgets/pull/12 --comments",
		"gh pr view 12 --json title,body,baseRefName",
		"gh pr view 12 --json=title --jq .title",
		"gh pr view 12 -q '.title | ascii_downcase' --json title",
		"gh pr view 12 -R acme/widgets",
		"gh pr view 12 --repo=acme/widgets",
		"gh pr view 12 -Racme/widgets",
		"gh pr diff 12 --name-only",
		"gh pr diff https://github.com/Acme/Widgets/pull/12 --patch",
		"gh pr checks 12 --required",
		"gh pr list --state open --limit 5 --author bob",
		"gh api repos/acme/widgets/pulls/12/files",
		"gh api repos/acme/widgets/pulls/12/comments --paginate --jq '.[].body'",
		"gh api 'repos/acme/widgets/commits?per_page=5'",
		"gh api /repos/acme/widgets/contents/README.md",
		"gh api 'repos/{owner}/{repo}/pulls/12'",
		"gh api repos/acme/widgets/check-runs/9 -i",
		"gh api repos/acme/widgets/compare/main...HEAD",
		"gh api repos/acme/widgets/compare/main...feature%2Fx",
	} {
		if v := p.Check(in); !v.Allow || v.Command != in {
			t.Errorf("%q: %+v", in, v)
		}
	}
	if v := p.Check("git log -1"); !v.Allow {
		t.Errorf("git under pr: %+v", v)
	}
}

func TestGHRefused(t *testing.T) {
	p := Policy{Level: PR, Repos: []string{"acme/widgets"}}
	tests := []struct{ in, says string }{
		{"gh", "name a gh command"},
		{"gh pr", "name a gh pr command"},
		{"gh auth token", "auth is denied"},
		{"gh pr checkout 12", "checkout is denied"},
		{"gh pr comment 12 -b x", "comment is denied"},
		{"gh pr merge 12", "merge is denied"},
		{"gh pr review 12 --approve", "review is denied"},
		{"gh pr close 12", "close is denied"},
		{"gh pr edit 12", "edit is denied"},
		{"gh pr ready 12", "ready is denied"},
		{"gh pr create", "create is denied"},
		{"gh repo delete x", "repo is denied"},
		{"gh issue create", "issue is denied"},
		{"gh alias set x y", "alias is denied"},
		{"gh extension exec x", "extension is denied"},
		{"gh pr view 12 --web", "isn't allowed"},
		{"gh pr view 12 -w", "isn't allowed"},
		{"gh pr view 12 --comments=x", "takes no value"},
		{"gh pr view 12 --json", "needs a value"},
		{"gh pr view https://github.com/other/repo/pull/3", "other/repo"},
		{"gh pr view 12 -R other/repo", "other/repo"},
		{"gh pr view 12 --repo=other/repo", "other/repo"},
		{"gh pr view 12 -Rother/repo", "other/repo"},
		{"gh pr diff https://evil.example/acme/widgets/pull/12", "number, or its github.com URL"},
		{"gh pr list 12", "takes no argument"},
		{"gh pr list --search 'repo:other/secret'", "isn't allowed"},
		{"gh pr list -S x", "isn't allowed"},
		{"gh pr list --author 'bob repo:other/secret'", "plain value"},
		{"gh pr list --author=repo:other/x", "plain value"},
		{"gh pr list --label 'a) OR (repo:o/x'", "plain value"},
		{"gh pr list --base=x:y", "plain value"},
		{"gh pr list --state 'open repo:o/x'", "plain value"},
		{"gh api repos/acme/widgets/pulls --cache 1h", "isn't allowed"},
		{"gh api repos/acme/widgets/pulls --jq '$ENV'", "environment"},
		{"gh api repos/acme/widgets/pulls --jq env", "environment"},
		{"gh api repos/acme/widgets/pulls --jq=env.HOME", "environment"},
		{"gh api repos/acme/widgets/pulls -q '$ENV.GH_TOKEN'", "environment"},
		{"gh pr view 1 -q'$ENV'", "environment"},
		{"gh pr list --jq '$ENV'", "environment"},
		{"gh api repos/acme/widgets/pulls/../../other/repo/pulls/1", "can't go up"},
		{"gh api repos/acme/widgets/pulls/%2e%2e/%2e%2e/x", "can't go up"},
		{"gh api repos/acme/widgets/pulls/..%2f..%2fx", "can't go up"},
		{"gh api repos/acme/widgets/contents/./x", "can't go up"},
		{"gh api 'repos/acme/widgets/pulls/..#x'", "no fragment"},
		{"gh pr checks 12 --watch", "isn't allowed"},
		{"gh api repos/acme/widgets/pulls/12 -X POST", "isn't allowed"},
		{"gh api repos/acme/widgets/pulls/12 --method DELETE", "isn't allowed"},
		{"gh api repos/acme/widgets/issues -f title=x", "isn't allowed"},
		{"gh api repos/acme/widgets/issues -F title=x", "isn't allowed"},
		{"gh api repos/acme/widgets/issues --field a=b", "isn't allowed"},
		{"gh api repos/acme/widgets/issues --raw-field a=b", "isn't allowed"},
		{"gh api repos/acme/widgets/issues --input x", "isn't allowed"},
		{"gh api repos/acme/widgets/pulls/1 -H 'X-HTTP-Method-Override: DELETE'", "isn't allowed"},
		{"gh api repos/acme/widgets/pulls/1 --hostname x.example", "isn't allowed"},
		{"gh api graphql", "only"},
		{"gh api user", "only"},
		{"gh api notifications", "only"},
		{"gh api repos/other/repo/pulls/1", "other/repo"},
		{"gh api repos/acme/widgets", "only"},
		{"gh api repos/acme/widgets/hooks", "only"},
		{"gh api repos/acme/widgets/actions/secrets", "only"},
		{"gh api repos/acme/widgets/pulls/../../other/repo/pulls", "up"},
		{"gh api repos/acme/widgets/pulls/%2e%2e/x", "up"},
		{"gh api https://api.github.com/repos/acme/widgets/pulls", "only"},
		{"gh api", "one endpoint"},
		{"gh api repos/acme/widgets/pulls repos/acme/widgets/issues", "one endpoint"},
	}
	for _, tt := range tests {
		v := p.Check(tt.in)
		if v.Allow {
			t.Errorf("%q allowed", tt.in)
			continue
		}
		if !strings.Contains(v.Reason, tt.says) {
			t.Errorf("%q: reason %q doesn't say %q", tt.in, v.Reason, tt.says)
		}
	}
	if v := (Policy{Level: PR}).Check("gh pr view https://github.com/acme/widgets/pull/1"); v.Allow {
		t.Error("a policy with no repos let a URL through")
	}
	if v := (Policy{Level: PR}).Check("gh pr view 1"); !v.Allow {
		t.Errorf("a bare number, which reads the working directory's repo: %+v", v)
	}
}

func TestGHGoesThroughTheWrapper(t *testing.T) {
	for _, tt := range []struct{ gh, in, want string }{
		{"/s/t/bin/gh", "gh pr view 12 --json title", "/s/t/bin/gh pr view 12 --json title"},
		{"/s/t/bin/gh", "'gh' pr diff 12", "/s/t/bin/gh pr diff 12"},
		{"/s/my train/bin/gh", "gh api repos/acme/widgets/pulls/1", "'/s/my train/bin/gh' api repos/acme/widgets/pulls/1"},
		{"", "gh pr checks 12", "gh pr checks 12"},
	} {
		p := Policy{Level: PR, Repos: []string{"acme/widgets"}, GH: tt.gh}
		if v := p.Check(tt.in); !v.Allow || v.Command != tt.want {
			t.Errorf("%q: %+v, want %q", tt.in, v, tt.want)
		}
	}
	// A refused command is refused, and git commands keep their word.
	p := Policy{Level: PR, GH: "/s/t/bin/gh"}
	if v := p.Check("gh auth token"); v.Allow {
		t.Errorf("gh auth token: %+v", v)
	}
	if v := p.Check("git ls-files"); !v.Allow || v.Command != "git ls-files" {
		t.Errorf("git ls-files: %+v", v)
	}
	// Nothing can put another word first: a path, an assignment, env.
	for _, in := range []string{"/usr/bin/gh pr view 1", "X=1 gh pr view 1", "env gh pr view 1", "command gh pr view 1", "./gh pr view 1"} {
		if v := p.Check(in); v.Allow {
			t.Errorf("%q allowed as %q", in, v.Command)
		}
	}
}
