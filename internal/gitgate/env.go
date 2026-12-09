package gitgate

import (
	"fmt"
	"slices"
	"strings"

	"github.com/bluegardenproject/tracks/internal/shellx"
)

// EmptyTree is the id of git's empty tree. As GIT_ATTR_SOURCE it makes
// git read no .gitattributes from the checkout, so a pull request can't
// pick a diff, textconv or filter driver for its files by naming it.
const EmptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

// configOverrides are set through the environment, where they beat the
// repo's own config: each turns off something a read command could run
// or ask a program for. A driver the config defines (diff.external,
// diff.<name>.textconv, filter.<name>.clean) can't be named here, so the
// attribute source above and the flags the gate adds cover those.
var configOverrides = [][2]string{
	{"core.fsmonitor", "false"},     // a hook that runs when git checks the index
	{"core.hooksPath", "/dev/null"}, // hooks
	{"core.pager", "cat"},           // a pager is a program
	{"core.attributesFile", "/dev/null"},
	{"core.excludesFile", "/dev/null"},
	{"log.showSignature", "false"}, // runs gpg for every commit
	{"gc.auto", "0"},
	{"maintenance.auto", "false"},
	{"gpg.program", "false"}, // a signature check runs the program the config names
	{"gpg.openpgp.program", "false"},
	{"gpg.x509.program", "false"},
	{"gpg.ssh.program", "false"},
}

// Checkout is a pull request's worktree, which git is pointed at from
// the pane's environment while the train's working directory is an empty
// folder of its own: the train never runs in a folder a pull request chose, so
// nothing from the pull request loads as settings, skills or hooks.
type Checkout struct {
	WorkTree string // the worktree's folder
	GitDir   string // its git directory, as its .git file says
}

// A Var is an environment variable of the pane.
type Var struct{ Name, Value string }

// Env is what the pane's environment holds for the gate's answers to
// hold: git reads plainly, with no program of the repo's config run and
// no prompt, and a checkout, if there is one, is the repo git works on.
func Env(c *Checkout) []Var {
	vars := []Var{
		{"GIT_CONFIG_GLOBAL", "/dev/null"}, {"GIT_CONFIG_SYSTEM", "/dev/null"}, {"GIT_CONFIG_NOSYSTEM", "1"},
		{"GIT_TERMINAL_PROMPT", "0"}, {"GIT_OPTIONAL_LOCKS", "0"}, {"GIT_NO_LAZY_FETCH", "1"},
		{"GIT_PAGER", "cat"}, {"GIT_PAGER_IN_USE", "1"}, {"GIT_ATTR_SOURCE", EmptyTree},
	}
	overrides := configOverrides
	if c != nil {
		vars = append(vars, Var{"GIT_DIR", c.GitDir}, Var{"GIT_WORK_TREE", c.WorkTree})
		// The worktree was made with symlinks as plain files holding their
		// target text; git reads them that way too, so they stay clean.
		overrides = append(slices.Clone(overrides), [2]string{"core.symlinks", "false"})
	}
	vars = append(vars, Var{"GIT_CONFIG_COUNT", fmt.Sprint(len(overrides))})
	for i, kv := range overrides {
		vars = append(vars, Var{fmt.Sprintf("GIT_CONFIG_KEY_%d", i), kv[0]}, Var{fmt.Sprintf("GIT_CONFIG_VALUE_%d", i), kv[1]})
	}
	return append(vars, Var{"GH_PROMPT_DISABLED", "1"}, Var{"GH_PAGER", "cat"}, Var{"GH_NO_UPDATE_NOTIFIER", "1"})
}

// Prelude is shell that puts a train's pane in an environment the gate's
// answers hold in: it unsets every GIT_* variable the pane inherited and
// GH_REPO, which would point gh at another repo, then sets Env. With a
// wrapper folder (the level that may run gh), it goes first on the PATH,
// so the gate's `gh` is the wrapper.
func Prelude(c *Checkout, wrapperDir string) string {
	var b strings.Builder
	b.WriteString(`for v in $(env | sed -n 's/^\(GIT_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$v"; done; unset GH_REPO; export`)
	for _, v := range Env(c) {
		b.WriteString(" " + v.Name + "=" + shellx.QuoteIfNeeded(v.Value))
	}
	b.WriteString("; ")
	if wrapperDir != "" {
		b.WriteString("export PATH=" + shellx.QuoteIfNeeded(wrapperDir) + `:"$PATH"; `)
	}
	return b.String()
}

// ghPassthrough is what gh keeps of the pane's environment: where to
// find itself, its login, its folders and the network. Nothing else
// gets through, so a jq program (gh's --jq reads the whole environment
// as $ENV) or a flag can't print a token or a key the pane holds.
// GH_TOKEN and GITHUB_TOKEN are not here: gh reads the user's login from
// its own config folder.
var ghPassthrough = []string{
	"PATH", "HOME", "USER", "LOGNAME", "TMPDIR", "LANG", "LC_ALL", "TERM",
	"XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME", "XDG_DATA_HOME", "GH_CONFIG_DIR",
	"SSL_CERT_FILE", "SSL_CERT_DIR", "HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY", "ALL_PROXY",
	"https_proxy", "http_proxy", "no_proxy", "all_proxy",
}

// Wrapper is the script of the `gh` a pane finds first on its PATH: it
// runs the real gh at realGH with the environment ghPassthrough lists and
// the git variables Env sets, which gh's own git calls need.
func Wrapper(realGH string, c *Checkout) string {
	var b strings.Builder
	b.WriteString("#!/bin/sh\nexec /usr/bin/env -i")
	for _, name := range ghPassthrough {
		b.WriteString(" ${" + name + "+" + name + `="$` + name + `"}`)
	}
	for _, v := range Env(c) {
		b.WriteString(" " + v.Name + "=" + shellx.QuoteIfNeeded(v.Value))
	}
	b.WriteString(" " + shellx.QuoteIfNeeded(realGH) + " \"$@\"\n")
	return b.String()
}

// MinGit is the oldest git the gate's environment holds in: GIT_ATTR_SOURCE,
// which keeps a pull request's attributes from naming drivers, is from 2.40.
const MinGit = "2.40"

// CheckVersion reads the output of `git --version` and says whether this
// git honours GIT_ATTR_SOURCE; an older one would ignore it silently.
func CheckVersion(out string) error {
	f := strings.Fields(out)
	if len(f) < 3 || f[0] != "git" || f[1] != "version" {
		return fmt.Errorf("can't tell git's version from %q", strings.TrimSpace(out))
	}
	var major, minor int
	if _, err := fmt.Sscanf(f[2], "%d.%d", &major, &minor); err != nil {
		return fmt.Errorf("can't tell git's version from %q", strings.TrimSpace(out))
	}
	if major < 2 || (major == 2 && minor < 40) {
		return fmt.Errorf("git %s is older than %s, which a train with git or a pull request needs to keep a pull request's attributes from naming programs to run", f[2], MinGit)
	}
	return nil
}
