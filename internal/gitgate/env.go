package gitgate

import (
	"fmt"
	"strings"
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
}

// Prelude is shell that puts a train's pane in an environment the gate's
// answers hold in: it unsets every GIT_* variable the pane inherited and
// GH_REPO, which would point gh at another repo, then sets what makes git
// and gh read plainly and never ask.
func Prelude() string {
	var b strings.Builder
	b.WriteString(`for v in $(env | sed -n 's/^\(GIT_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$v"; done; unset GH_REPO; `)
	b.WriteString("export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null GIT_CONFIG_NOSYSTEM=1 " +
		"GIT_TERMINAL_PROMPT=0 GIT_OPTIONAL_LOCKS=0 GIT_PAGER=cat GIT_PAGER_IN_USE=1 GIT_ATTR_SOURCE=" + EmptyTree + " ")
	fmt.Fprintf(&b, "GIT_CONFIG_COUNT=%d", len(configOverrides))
	for i, kv := range configOverrides {
		fmt.Fprintf(&b, " GIT_CONFIG_KEY_%d=%s GIT_CONFIG_VALUE_%d=%s", i, kv[0], i, kv[1])
	}
	b.WriteString("; export GH_PROMPT_DISABLED=1 GH_PAGER=cat GH_NO_UPDATE_NOTIFIER=1; ")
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
		return fmt.Errorf("git %s is older than %s, which a train with git needs to keep a pull request's attributes from naming programs to run", f[2], MinGit)
	}
	return nil
}
