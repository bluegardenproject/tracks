package gitgate

import (
	"net/url"
	"regexp"
	"strings"
)

// ghFlag is a gh flag; value says it takes one, given as the next word,
// attached with = (long) or right after it (short).
type ghFlag struct {
	value  bool
	repo   bool // its value is a repo, owner/name, which must be allowed
	strict bool // its value goes into a search: plain characters only
	jq     bool // its value is a jq program, which may not read the environment
}

// ghFlags are the flags of each gh command a train may run. Left out on
// purpose: --web, which opens a browser, --watch, which never ends, and
// for api every flag that makes it a write (-X, --method, -f, -F, --field,
// --raw-field, --input), a header (-H), --hostname and --cache (it writes
// files), and for pr list --search, whose text goes to GitHub's search
// as it is.
var ghFlags = map[string]map[string]ghFlag{
	"pr view":   ghSet("--comments -c --json* --jq*J -q*J --template* -t* --repo*R"),
	"pr diff":   ghSet("--name-only --patch --color* --repo*R"),
	"pr checks": ghSet("--required --json* --jq*J -q*J --template* -t* --repo*R"),
	"pr list": ghSet("--state*S -s*S --limit*S -L*S --json* --jq*J -q*J --template* -t* --author*S -A*S " +
		"--base*S -B*S --head*S -H*S --label*S -l*S --draft -d --repo*R"),
	"api": ghSet("--jq*J -q*J --template* -t* --paginate --slurp --include -i --silent"),
}

// ghSet reads flags: a name alone is a flag, name* one with a value, name*R
// one whose value is a repo, name*S one whose value is plain (it goes into
// a search), name*J one whose value is a jq program, and names given with a - and a letter in
// the same list are the same flag's short form.
func ghSet(s string) map[string]ghFlag {
	out := map[string]ghFlag{}
	for _, f := range strings.Fields(s) {
		var fl ghFlag
		switch {
		case strings.HasSuffix(f, "*R"):
			f, fl = strings.TrimSuffix(f, "*R"), ghFlag{value: true, repo: true}
		case strings.HasSuffix(f, "*S"):
			f, fl = strings.TrimSuffix(f, "*S"), ghFlag{value: true, strict: true}
		case strings.HasSuffix(f, "*J"):
			f, fl = strings.TrimSuffix(f, "*J"), ghFlag{value: true, jq: true}
		case strings.HasSuffix(f, "*"):
			f, fl = strings.TrimSuffix(f, "*"), ghFlag{value: true}
		}
		out[f] = fl
	}
	return out
}

func init() {
	// -R is --repo's short form.
	for _, set := range ghFlags {
		if f, ok := set["--repo"]; ok {
			set["-R"] = f
		}
	}
}

// searchValue is what a flag's value may hold when gh puts it into a
// search query.
var searchValue = regexp.MustCompile(`^[A-Za-z0-9._/@-]+$`)

var (
	prURLRe = regexp.MustCompile(`^(?:https?://)?(?:www\.)?github\.com/([^/]+/[^/]+)/pull/\d+(?:[/?#].*)?$`)
	// endpointRe is the part of the API gh api may read: repos/<owner>/<name>/
	// and one of the parts a pull request review needs.
	endpointRe = regexp.MustCompile(`^/?repos/([^/]+/[^/]+)/(?:pulls|issues|commits|compare|check-runs|check-suites|statuses|contents|git)(?:[/?].*)?$`)
)

// ghCommands lists what a train may run, for a refusal.
const ghCommands = "gh pr view|diff|checks|list, and gh api <endpoint> (GET only) for repos/<owner>/<name>/{pulls,issues,commits,compare,check-runs,check-suites,statuses,contents,git}/…"

// checkGH decides a command whose first word is gh, for a train with
// the pr level.
func (p Policy) checkGH(command string, words []word) Verdict {
	if len(words) < 2 {
		return deny("name a gh command. Allowed: %s.", ghCommands)
	}
	key, args := words[1].text, words[2:]
	if key == "pr" {
		if len(args) == 0 {
			return deny("name a gh pr command. Allowed: %s.", ghCommands)
		}
		key, args = "pr "+args[0].text, args[1:]
	}
	set, ok := ghFlags[key]
	if !ok {
		return deny("gh %s is denied: this train may run only %s.", strings.TrimPrefix(key, "pr "), ghCommands)
	}
	var positional []string
	for i := 0; i < len(args); i++ {
		a := args[i].text
		if !strings.HasPrefix(a, "-") || a == "-" {
			positional = append(positional, a)
			continue
		}
		name, attached, has := a, "", false
		if strings.HasPrefix(a, "--") {
			name, attached, has = strings.Cut(a, "=")
		} else if len(a) > 2 {
			name, attached, has = a[:2], strings.TrimPrefix(a[2:], "="), true
		}
		f, ok := set[name]
		switch {
		case !ok:
			return deny("gh %s %s isn't allowed: it can write, open a browser or reach beyond the pull request. Flags allowed: %s.", key, name, ghNames(set))
		case !f.value && has:
			return deny("gh %s %s takes no value.", key, name)
		}
		if !f.value {
			continue
		}
		if !has {
			if i+1 >= len(args) {
				return deny("gh %s %s needs a value after it.", key, name)
			}
			i++
			attached = args[i].text
		}
		if f.strict && !searchValue.MatchString(attached) {
			return deny("gh %s %s takes a plain value (letters, digits, . _ / @ -): it goes into a search, where anything else could widen it to other repos.", key, name)
		}
		if f.jq && strings.Contains(strings.ToLower(attached), "env") {
			return deny("gh %s %s: a jq program naming env or $ENV could read the environment, and is refused; leave it out.", key, name)
		}
		if f.repo && !p.repoAllowed(attached) {
			return deny("gh %s names the repo %s, which this train may not: it may name %s.", key, attached, p.reposText())
		}
	}
	if key == "api" {
		return p.checkAPI(command, positional)
	}
	if len(positional) > 0 && key == "pr list" {
		return deny("gh pr list takes no argument; use --author, --base, --head, --label or --state.")
	}
	for _, a := range positional {
		if m := prURLRe.FindStringSubmatch(a); m != nil {
			if !p.repoAllowed(m[1]) {
				return deny("gh %s names a pull request of %s, which this train may not: it may name %s.", key, m[1], p.reposText())
			}
		} else if strings.Contains(a, "://") || strings.HasPrefix(a, "github.com") {
			return deny("gh %s %s: give a pull request's number, or its github.com URL.", key, a)
		}
	}
	return Verdict{Allow: true, Command: command}
}

func (p Policy) checkAPI(command string, positional []string) Verdict {
	if len(positional) != 1 {
		return deny("gh api takes one endpoint, such as repos/<owner>/<name>/pulls/<n>/files.")
	}
	endpoint := positional[0]
	path, _, _ := strings.Cut(endpoint, "?")
	m := endpointRe.FindStringSubmatch(endpoint)
	switch {
	case m == nil:
		return deny("gh api %s is denied: this train may read only %s.", endpoint, ghCommands)
	case strings.Contains(endpoint, "#"):
		return deny("gh api %s is denied: an endpoint has no fragment.", endpoint)
	case goesUp(path) || strings.Contains(strings.TrimPrefix(path, "/"), "//"):
		return deny("gh api %s is denied: an endpoint can't go up or hold empty parts.", endpoint)
	case !p.repoAllowed(m[1]):
		return deny("gh api names the repo %s, which this train may not: it may name %s.", m[1], p.reposText())
	}
	return Verdict{Allow: true, Command: command}
}

// goesUp says whether an endpoint path, once percent-decoded, has a part
// that is . or ..: it would leave the repo's endpoints. A compare range,
// main...feature, is one part and fine.
func goesUp(path string) bool {
	decoded, err := url.PathUnescape(path)
	if err != nil {
		return true
	}
	for _, part := range strings.Split(decoded, "/") {
		if part == "." || part == ".." {
			return true
		}
	}
	return false
}

func (p Policy) reposText() string {
	if len(p.Repos) == 0 {
		return "none (a number or {owner}/{repo} reads the working directory's repo)"
	}
	return strings.Join(p.Repos, ", ")
}

func ghNames(set map[string]ghFlag) string {
	var out []string
	for f, fl := range set {
		if fl.value {
			f += " <value>"
		}
		out = append(out, f)
	}
	return strings.Join(listSorted(out), " ")
}
