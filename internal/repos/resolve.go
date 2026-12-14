package repos

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/bluegardenproject/tracks/internal/store"
)

// Slug is the GitHub owner/name of the repo whose origin is remote, "" for
// a remote that isn't on github.com.
func Slug(remote string) string {
	u, err := url.Parse(webURL(remote))
	if err != nil || !strings.EqualFold(u.Hostname(), "github.com") {
		return ""
	}
	path := strings.Trim(u.Path, "/")
	if strings.Count(path, "/") != 1 {
		return ""
	}
	return path
}

// Slug is the GitHub owner/name of e's origin, "" without one on github.com.
func (e Entry) Slug() string { return Slug(e.Remote) }

// NotFoundError is a name that no repo answers to.
type NotFoundError struct {
	Ref   string
	Names []string // every repo's name
}

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("no repo is named %s. Repos: %s.", e.Ref, nameList(e.Names))
}

// Match is a repo a name could mean.
type Match struct{ Name, Slug, Path string }

// AmbiguousError is a name that several repos answer to.
type AmbiguousError struct {
	Ref     string
	Matches []Match
}

func (e *AmbiguousError) Error() string {
	parts := make([]string, len(e.Matches))
	for i, m := range e.Matches {
		parts[i] = m.Name + " (" + strings.Join(nonEmpty(m.Slug, m.Path), ", ") + ")"
	}
	return fmt.Sprintf("%s could be %s. Use the name from the Repositories tab.", e.Ref, strings.Join(parts, " or "))
}

// Resolve finds the repo that ref names among all. A repo's name from the
// Repositories tab comes first, exactly as typed, then with any case. When
// none has it, ref may be a repo's GitHub owner/name, the name alone or
// its folder's name, in any case; slug gives a repo's owner/name, "" when
// it has none, and may be nil. The first of these steps that finds
// exactly one repo decides; one that finds several is ambiguous.
func Resolve(all []store.Repo, ref string, slug func(store.Repo) string) (store.Repo, error) {
	ref = strings.TrimSpace(ref)
	slugs := map[string]string{} // by path: no two repos share one
	slugOf := func(r store.Repo) string {
		if slug == nil {
			return ""
		}
		if s, ok := slugs[r.Path]; ok {
			return s
		}
		slugs[r.Path] = slug(r)
		return slugs[r.Path]
	}
	steps := []func(store.Repo) bool{
		func(r store.Repo) bool { return r.Name == ref },
		func(r store.Repo) bool { return strings.EqualFold(r.Name, ref) },
		func(r store.Repo) bool {
			s := slugOf(r)
			_, bare, _ := strings.Cut(s, "/")
			return s != "" && (strings.EqualFold(s, ref) || strings.EqualFold(bare, ref)) ||
				strings.EqualFold(filepath.Base(r.Path), ref)
		},
	}
	for _, matches := range steps {
		var found []store.Repo
		for _, r := range all {
			if ref != "" && matches(r) {
				found = append(found, r)
			}
		}
		switch len(found) {
		case 0:
		case 1:
			return found[0], nil
		default:
			e := &AmbiguousError{Ref: ref}
			for _, r := range found {
				e.Matches = append(e.Matches, Match{Name: r.Name, Slug: slugOf(r), Path: r.Path})
			}
			return store.Repo{}, e
		}
	}
	names := make([]string, len(all))
	for i, r := range all {
		names[i] = r.Name
	}
	return store.Repo{}, &NotFoundError{Ref: ref, Names: names}
}

func nameList(names []string) string {
	if len(names) == 0 {
		return "none yet"
	}
	return strings.Join(names, ", ")
}

// nonEmpty is the values that aren't empty.
func nonEmpty(v ...string) []string {
	var out []string
	for _, s := range v {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}
