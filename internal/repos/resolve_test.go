package repos

import (
	"errors"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/store"
)

func TestSlug(t *testing.T) {
	for remote, want := range map[string]string{
		"git@github.com:acme/api.git":          "acme/api",
		"https://github.com/Acme/API":          "Acme/API",
		"ssh://git@github.com/acme/api.git":    "acme/api",
		"https://user:pw@github.com/acme/api/": "acme/api",
		"git@gitlab.com:acme/api.git":          "",
		"https://github.com/acme/api/sub/deep": "",
		"https://github.com/acme":              "",
		"/home/me/api":                         "",
		"":                                     "",
	} {
		if got := Slug(remote); got != want {
			t.Errorf("Slug(%q) = %q, want %q", remote, got, want)
		}
	}
}

func TestResolve(t *testing.T) {
	all := []store.Repo{
		{ID: 1, Name: "Acme API", Path: "/code/acme-api"},
		{ID: 2, Name: "Acme Web", Path: "/code/web"},
		{ID: 3, Name: "Other API", Path: "/work/api"},
		{ID: 4, Name: "docs", Path: "/code/handbook"},
	}
	slugs := map[int64]string{1: "acme/api", 2: "acme/web", 3: "other/api"}
	slug := func(r store.Repo) string { return slugs[r.ID] }

	for ref, want := range map[string]string{
		"Acme API":  "Acme API", // the Repositories tab's name
		"acme api":  "Acme API", // in any case
		"  docs ":   "docs",
		"acme/api":  "Acme API", // the GitHub slug
		"ACME/Web":  "Acme Web",
		"acme-api":  "Acme API", // the folder
		"web":       "Acme Web", // the bare name, and a folder
		"handbook":  "docs",
		"other/api": "Other API",
	} {
		got, err := Resolve(all, ref, slug)
		if err != nil || got.Name != want {
			t.Errorf("Resolve(%q) = %q, %v; want %q", ref, got.Name, err, want)
		}
	}

	_, err := Resolve(all, "api", slug)
	var amb *AmbiguousError
	if !errors.As(err, &amb) || len(amb.Matches) != 2 {
		t.Fatalf("Resolve(api) = %v; want it ambiguous between the two", err)
	}
	want := "api could be Acme API (acme/api, /code/acme-api) or Other API (other/api, /work/api). Use the name from the Repositories tab."
	if err.Error() != want {
		t.Errorf("message %q, want %q", err.Error(), want)
	}

	var missing *NotFoundError
	for _, ref := range []string{"nope", "", "acme"} {
		if _, err := Resolve(all, ref, slug); !errors.As(err, &missing) || len(missing.Names) != 4 {
			t.Errorf("Resolve(%q) = %v; want not found, listing the 4 names", ref, err)
		}
	}
	if _, err := Resolve(nil, "api", nil); err == nil || !strings.Contains(err.Error(), "none yet") {
		t.Errorf("no repos at all: %v", err)
	}
}

func TestResolvePrefersTheRepositoriesTabName(t *testing.T) {
	all := []store.Repo{
		{ID: 1, Name: "api", Path: "/code/service"},
		{ID: 2, Name: "Service", Path: "/code/api"},
	}
	got, err := Resolve(all, "api", nil)
	if err != nil || got.ID != 1 {
		t.Errorf("Resolve(api) = %+v, %v; want repo 1: a name beats another repo's folder", got, err)
	}

	same := []store.Repo{{ID: 1, Name: "API", Path: "/a"}, {ID: 2, Name: "api", Path: "/b"}}
	if got, err := Resolve(same, "api", nil); err != nil || got.ID != 2 {
		t.Errorf("exact case: %+v, %v; want repo 2", got, err)
	}
	var amb *AmbiguousError
	if _, err := Resolve(same, "Api", nil); !errors.As(err, &amb) {
		t.Errorf("names that differ only in case, asked in a third: %v; want ambiguous", err)
	}
}
