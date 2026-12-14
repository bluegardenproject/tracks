package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/bluegardenproject/tracks/internal/repos"
	"github.com/bluegardenproject/tracks/internal/store"
)

func TestPrintRepos(t *testing.T) {
	entries := []repos.Entry{
		{Repo: store.Repo{Name: "Acme API", Path: "/code/acme-api"}, Remote: "https://github.com/acme/api"},
		{Repo: store.Repo{Name: "docs", Path: "/code/handbook"}},
	}
	var out bytes.Buffer
	if err := printRepos(&out, entries); err != nil {
		t.Fatal(err)
	}
	want := "NAME      GITHUB    PATH\n" +
		"Acme API  acme/api  /code/acme-api\n" +
		"docs      -         /code/handbook\n"
	if out.String() != want {
		t.Errorf("printed\n%s\nwant\n%s", out.String(), want)
	}
	out.Reset()
	if err := printRepos(&out, nil); err != nil || out.String() != "No repos. The Repositories tab adds them.\n" {
		t.Errorf("no repos: %q, %v", out.String(), err)
	}
}

func TestListReposWritesNothing(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	if got, err := listRepos(ctx, filepath.Join(dir, "state", "tracks.db")); err != nil || got != nil {
		t.Errorf("without a database: %v, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "state")); err == nil {
		t.Error("listing repos created the state folder")
	}

	path := filepath.Join(dir, "tracks.db")
	db, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := filepath.Join(dir, "acme-api")
	if err := os.Mkdir(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddRepo(ctx, store.Repo{Name: "Acme API", Path: repo, BaseBranch: "main"}); err != nil {
		t.Fatal(err)
	}
	got, err := listRepos(ctx, path)
	if err != nil || len(got) != 1 || got[0].Name != "Acme API" || got[0].Path != repo {
		t.Errorf("listRepos = %+v, %v; want the one repo", got, err)
	}
}
