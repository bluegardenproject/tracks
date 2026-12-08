package train

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxTitle is the longest title of a train, in characters.
const MaxTitle = 60

// maxHandle is the longest handle.
const maxHandle = 32

// CheckTitle says why title can't be a train's, nil when it can: one
// line of at most MaxTitle characters. An empty title is none.
func CheckTitle(title string) error {
	switch {
	case strings.ContainsFunc(title, unicode.IsControl):
		return fmt.Errorf("a title is one line, without line breaks or control characters")
	case utf8.RuneCountInString(strings.TrimSpace(title)) > MaxTitle:
		return fmt.Errorf("a title is up to %d characters; this one has %d", MaxTitle, utf8.RuneCountInString(strings.TrimSpace(title)))
	}
	return nil
}

// Slug is title as a handle: lower case, every run of characters other
// than a-z and 0-9 a hyphen, trimmed of hyphens, and cut to limit
// characters at a hyphen where it can. "" when nothing is left.
func Slug(title string, limit int) string {
	var b strings.Builder
	hyphen := false
	for _, r := range strings.ToLower(title) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			if hyphen && b.Len() > 0 {
				b.WriteByte('-')
			}
			hyphen = false
			b.WriteRune(r)
			continue
		}
		hyphen = true
	}
	s := b.String()
	if len(s) > limit {
		cut := s[:limit]
		if s[limit] != '-' {
			if i := strings.LastIndexByte(cut, '-'); i > 0 {
				cut = cut[:i]
			}
		}
		s = strings.TrimRight(cut, "-")
	}
	return s
}

// HandleFromTitle is a handle for a train called title that taken
// doesn't hold: the title's Slug, with prefix and a hyphen in front of
// one that doesn't start with a letter; with -2, -3, … after it when
// that is taken or reserved. A title with no slug, or none, gives
// prefix-1, prefix-2, …: the smallest number taken doesn't hold.
func HandleFromTitle(prefix, title string, taken func(string) bool) (string, error) {
	if err := CheckPrefix(prefix); err != nil {
		return "", err
	}
	free := func(h string) bool { return CheckHandle(h) == nil && !slices.Contains(reserved, h) && !taken(h) }
	if slug := Slug(title, maxHandle); slug != "" {
		if slug[0] < 'a' || slug[0] > 'z' {
			slug = prefixed(prefix, title)
		}
		if free(slug) {
			return slug, nil
		}
		if h, ok := numbered(slug, 2, free); ok {
			return h, nil
		}
		return "", fmt.Errorf("no free handle for %q", title)
	}
	if h, ok := numbered(prefix, 1, free); ok {
		return h, nil
	}
	return "", fmt.Errorf("no free handle for %s", prefix)
}

// prefixed is title's Slug with prefix and a hyphen in front, cut at a
// hyphen to a handle's length, or just cut when that would leave the
// prefix alone.
func prefixed(prefix, title string) string {
	h := Slug(prefix+"-"+Slug(title, maxHandle), maxHandle)
	if h == prefix {
		h = strings.TrimRight((prefix + "-" + Slug(title, maxHandle))[:maxHandle], "-")
	}
	return h
}

// numbered is base, a hyphen and the smallest number from or more that
// gives a handle free accepts, base cut to leave room for it.
func numbered(base string, from int, free func(string) bool) (string, bool) {
	for n := from; n < 10_000; n++ {
		suffix := "-" + strconv.Itoa(n)
		if h := Slug(base, maxHandle-len(suffix)) + suffix; len(h) > len(suffix) && free(h) {
			return h, true
		}
	}
	return "", false
}
