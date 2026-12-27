package team

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var idPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// quote shows untrusted input in an error without echoing all of it.
func quote(s string) string {
	if len(s) > 40 {
		s = strings.ToValidUTF8(s[:40], "") + "…"
	}
	return "\"" + strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return '?'
		}
		return r
	}, s) + "\""
}

// safeText allows newlines and tabs, and rejects the controls that can
// rewrite a terminal or reorder what a reader sees.
func safeText(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		switch {
		case r == '\n' || r == '\t':
		case unicode.IsControl(r):
			return false
		case r == 0x2028 || r == 0x2029 || r == 0x061C || r == 0x200E || r == 0x200F:
			return false
		case r >= 0x202A && r <= 0x202E, r >= 0x2066 && r <= 0x2069:
			return false
		}
	}
	return true
}

func text(field, s string, limit int) error {
	switch {
	case strings.TrimSpace(s) == "":
		return fail(ErrInvalid, "%s is required", field)
	case len(s) > limit:
		return fail(ErrInvalid, "%s is over %d bytes", field, limit)
	case !safeText(s):
		return fail(ErrInvalid, "%s has unsafe characters", field)
	}
	return nil
}

func option(s string) error {
	if err := text("option", s, MaxOption); err != nil {
		return err
	}
	if s != strings.TrimSpace(s) || strings.ContainsAny(s, "\n\t") {
		return fail(ErrInvalid, "option %s must be one trimmed line", quote(s))
	}
	return nil
}

func options(opts []string) error {
	if len(opts) < MinOptions || len(opts) > MaxOptions {
		return fail(ErrInvalid, "a decision offers %d to %d options", MinOptions, MaxOptions)
	}
	seen := make(map[string]bool, len(opts))
	for _, o := range opts {
		if err := option(o); err != nil {
			return err
		}
		if seen[o] {
			return fail(ErrInvalid, "duplicate option %s", quote(o))
		}
		seen[o] = true
	}
	return nil
}

func revision(s string) error {
	if s == "" || len(s) > maxRevision || !utf8.ValidString(s) {
		return fail(ErrInvalid, "revision is required and at most %d bytes", maxRevision)
	}
	for _, r := range s {
		if !unicode.IsGraphic(r) || unicode.IsSpace(r) {
			return fail(ErrInvalid, "revision has spaces or unsafe characters")
		}
	}
	return nil
}
