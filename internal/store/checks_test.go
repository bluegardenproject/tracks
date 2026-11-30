package store

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
)

func TestChecksRoundTrip(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "tracks.db"))
	checks := []Check{{Name: "lint", Command: "pnpm lint && pnpm tsc"}, {Name: "test", Command: "pnpm test:unit {args}"}}
	added, err := s.AddRepo(ctx, Repo{Name: "shop", Path: "/src/shop", BaseBranch: "main", Checks: checks})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(added.Checks, checks) {
		t.Fatalf("added checks %+v; want %+v", added.Checks, checks)
	}
	if _, err := s.AddRepo(ctx, Repo{Name: "api", Path: "/src/api", BaseBranch: "main"}); err != nil {
		t.Fatal(err)
	}

	added.Checks = []Check{checks[1], checks[0]}
	updated, err := s.UpdateRepo(ctx, added)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(updated.Checks, added.Checks) {
		t.Errorf("updated checks %+v; want them in their new order", updated.Checks)
	}
	repos, err := s.Repos(ctx)
	if err != nil || len(repos) != 2 || repos[0].Checks != nil || !slices.Equal(repos[1].Checks, added.Checks) {
		t.Fatalf("Repos = %+v, %v", repos, err)
	}

	if err := s.DeleteRepo(ctx, added.ID); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM repo_checks").Scan(&left); err != nil || left != 0 {
		t.Errorf("checks after deleting their repo: %d, %v", left, err)
	}
}

func TestCheckNamesAreUniquePerRepo(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "tracks.db"))
	twice := []Check{{Name: "test", Command: "a"}, {Name: "test", Command: "b"}}
	if _, err := s.AddRepo(ctx, Repo{Name: "shop", Path: "/src/shop", BaseBranch: "main", Checks: twice}); err == nil {
		t.Fatal("two checks named test were stored")
	}
	if repos, _ := s.Repos(ctx); len(repos) != 0 {
		t.Errorf("the repo was stored without its checks: %+v", repos)
	}
}
