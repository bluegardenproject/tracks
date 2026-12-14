// Package remarks decides which top-level comments and review bodies on a
// PR wait for an answer: those of someone other than the PR's author,
// newer than the author's last word, and not a status bot's.
package remarks

import (
	"path"
	"strings"
	"time"
)

// Remark is something said on a PR: a top-level comment, a review's body,
// or an own reply in a review thread (threads are counted on their own,
// so others' comments there aren't remarks). Own is the PR author's or
// the gh user's, or carries Tracks' watermark: those are answers, not
// questions.
type Remark struct {
	Author string
	At     time.Time
	Own    bool
}

// reportOnly are the logins of bots that report and don't ask: CI,
// scanners, coverage, previews and releases, and the review bots whose
// findings are review threads, which count on their own. The scanners
// are the security and dependency ones whose PR summary comment sends
// to the vendor's own login for the findings: nobody answers those on
// the PR. Compared with Name's form of a login; a trailing * matches
// any ending.
var reportOnly = []string{
	"github-actions",
	"github-advanced-security",
	"dependabot",
	"renovate",
	"codecov",
	"codecov-commenter",
	"coveralls",
	"sonarcloud",
	"sonarqubecloud",
	"snyk-bot",
	"snyk-io",
	"socket-security",
	"wiz-inc",
	"semgrep-app",
	"gitguardian",
	"mend-bolt-for-github",
	"vercel",
	"netlify",
	"changeset-bot",
	"release-please",
	"coderabbitai",
	"copilot-pull-request-reviewer",
}

// Name is login as it's compared: lower case, without the [bot] REST
// adds and GraphQL leaves out.
func Name(login string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(login)), "[bot]")
}

// Ignored reports whether login is a status bot: one the built-in list
// names, or one of extra, the user's own (settings.yaml's
// ignore_commenters).
func Ignored(login string, extra []string) bool {
	login = Name(login)
	for _, list := range [][]string{reportOnly, extra} {
		for _, pattern := range list {
			if p := Name(pattern); p != "" {
				if ok, _ := path.Match(p, login); ok {
					return true
				}
			}
		}
	}
	return false
}

// Waiting counts the remarks that wait for an answer: not own, newer than
// the last own one, and not by an ignored author.
func Waiting(all []Remark, extra []string) int {
	var last time.Time
	for _, r := range all {
		if r.Own && r.At.After(last) {
			last = r.At
		}
	}
	n := 0
	for _, r := range all {
		if !r.Own && r.At.After(last) && !Ignored(r.Author, extra) {
			n++
		}
	}
	return n
}
