// Package prreview is a trusted, read-only GitHub pull request review
// provider: it reads one pull request with the gh CLI, pinned to the head
// revision it saw, and asks Claude for actionable findings without giving it
// tools, files, credentials or Tracks context. It writes nothing to GitHub.
package prreview

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	MaxChangeBytes   = 256 << 10
	MaxFindingsBytes = 64 << 10
	maxViewBytes     = 64 << 10
)

var fetchTimeout = 3 * time.Minute

// ErrTransient marks a temporary read failure, never a model or credential error.
var ErrTransient = errors.New("GitHub temporarily unavailable")

var (
	pullURL  = regexp.MustCompile(`^https://github\.com/([A-Za-z0-9][A-Za-z0-9-]{0,38})/([A-Za-z0-9._-]{1,100})/pull/([1-9][0-9]{0,8})$`)
	revision = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)
)

// ValidateURL accepts only https://github.com/owner/repo/pull/123.
func ValidateURL(raw string) error {
	m := pullURL.FindStringSubmatch(raw)
	if m == nil || m[2] == "." || m[2] == ".." {
		return errors.New("expected a pull request URL like https://github.com/owner/repo/pull/123")
	}
	return nil
}

type pullView struct {
	HeadRefOid   string `json:"headRefOid"`
	ChangedFiles int    `json:"changedFiles"`
	URL          string `json:"url"`
}

// Fetch returns the pull request's diff and the head revision that diff is
// for. The head is read before and after the diff; if it moved, the diff is
// not trusted and Fetch fails so the caller can retry on the new head.
func Fetch(ctx context.Context, raw, credentialRef string) (change, rev string, err error) {
	if err := ValidateURL(raw); err != nil {
		return "", "", err
	}
	if err := ValidateCredential(credentialRef); err != nil {
		return "", "", err
	}
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	env := append(baseEnv(), "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "GH_NO_EXTENSION_UPDATE_NOTIFIER=1",
		"GH_SPINNER_DISABLED=1", "GIT_TERMINAL_PROMPT=0", "NO_COLOR=1")
	if source := sourceFor(credentialRef); source != nil {
		token, err := source.Token(ctx)
		if err != nil {
			return "", "", err
		}
		env = append(env, "GH_TOKEN="+token)
	}
	gh := func(args ...string) ([]byte, error) {
		limit := maxViewBytes
		if args[1] == "diff" {
			limit = MaxChangeBytes
		}
		res, err := run(ctx, child{name: "gh", args: args, env: env, dir: os.TempDir(), limit: limit, timeout: ghTimeout})
		if err != nil {
			return nil, ghFailure(args[1], err, res.class)
		}
		return res.stdout, nil
	}
	view := func() (pullView, error) {
		out, err := gh("pr", "view", raw, "--json", "headRefOid,changedFiles,url")
		if err != nil {
			return pullView{}, err
		}
		var v pullView
		if json.Unmarshal(out, &v) != nil || !revision.MatchString(v.HeadRefOid) || v.ChangedFiles < 1 {
			return pullView{}, errors.New("gh pr view returned an unexpected answer")
		}
		if !strings.EqualFold(v.URL, raw) {
			return pullView{}, errors.New("the pull request URL resolves to a different pull request")
		}
		return v, nil
	}
	before, err := view()
	if err != nil {
		return "", "", err
	}
	out, err := gh("pr", "diff", raw, "--color", "never")
	if err != nil {
		return "", "", err
	}
	after, err := view()
	if err != nil {
		return "", "", err
	}
	if after.HeadRefOid != before.HeadRefOid || after.ChangedFiles != before.ChangedFiles {
		return "", "", errors.New("the pull request changed while its diff was read; fetch it again")
	}
	diff := string(out)
	if err := checkDiff(diff, before.ChangedFiles); err != nil {
		return "", "", err
	}
	return diff, before.HeadRefOid, nil
}

func ghFailure(sub string, err error, class stderrClass) error {
	if sub == "diff" && errors.Is(err, errTooLarge) {
		return fmt.Errorf("the pull request diff exceeds %d KiB", MaxChangeBytes>>10)
	}
	err = failure("gh pr "+sub, err)
	switch class {
	case stderrAuth:
		return fmt.Errorf("%w; check that gh is signed in to github.com or that the credential reference holds a valid token", err)
	case stderrNotFound:
		return fmt.Errorf("%w; the pull request was not found or the credentials cannot see it", err)
	case stderrTooBig:
		return fmt.Errorf("%w; GitHub considers the diff too large", err)
	case stderrTransient:
		return fmt.Errorf("%w: %w", ErrTransient, err)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("%w: %w", ErrTransient, err)
	}
	return err
}

// checkDiff rejects what cannot be a complete review input: empty, oversized,
// binary-looking, unterminated or with fewer files than GitHub counts.
func checkDiff(diff string, files int) error {
	switch {
	case strings.TrimSpace(diff) == "":
		return errors.New("the pull request has an empty diff")
	case len(diff) > MaxChangeBytes:
		return fmt.Errorf("the pull request diff exceeds %d KiB", MaxChangeBytes>>10)
	case strings.ContainsRune(diff, 0) || !utf8.ValidString(diff) || !strings.HasSuffix(diff, "\n") || !strings.HasPrefix(diff, "diff --git "):
		return errors.New("the pull request diff is incomplete or malformed")
	}
	count := strings.Count(diff, "\ndiff --git ") + 1
	for _, r := range diff {
		if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' {
			return errors.New("the pull request diff contains unsupported control characters")
		}
	}
	if count != files {
		return fmt.Errorf("the pull request diff is incomplete: %d of %d changed files", count, files)
	}
	return nil
}
