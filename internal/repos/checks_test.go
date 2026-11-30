package repos

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/store"
)

func TestAddChecksChecks(t *testing.T) {
	ctx := context.Background()
	dir := clone(t, "shop")
	s := service(t)
	for _, c := range []struct {
		checks []store.Check
		field  string
	}{
		{[]store.Check{{Name: " ", Command: "pnpm test"}}, "checks.0.name"},
		{[]store.Check{{Name: "Test", Command: "pnpm test"}}, "checks.0.name"},
		{[]store.Check{{Name: "-x", Command: "pnpm test"}}, "checks.0.name"},
		{[]store.Check{{Name: "unit test", Command: "pnpm test"}}, "checks.0.name"},
		{[]store.Check{{Name: strings.Repeat("t", 33), Command: "pnpm test"}}, "checks.0.name"},
		{[]store.Check{{Name: "test", Command: "a"}, {Name: "test", Command: "b"}}, "checks.1.name"},
		{[]store.Check{{Name: "test", Command: " "}}, "checks.0.command"},
		{[]store.Check{{Name: "test", Command: "pnpm lint\npnpm test"}}, "checks.0.command"},
		{[]store.Check{{Name: "test", Command: "pnpm test '{args}'"}}, "checks.0.command"},
		{[]store.Check{{Name: "lint", Command: "pnpm lint"}, {Name: "test", Command: `sh -c "pnpm test {args}"`}}, "checks.1.command"},
	} {
		r := store.Repo{Name: "shop", Path: dir, BaseBranch: "trunk", Checks: c.checks}
		if _, err := s.Add(ctx, r); field(err) != c.field {
			t.Errorf("Add(%+v): %v; want a problem with %s", c.checks, err, c.field)
		}
	}

	added, err := s.Add(ctx, store.Repo{Name: "shop", Path: dir, BaseBranch: "trunk", Checks: []store.Check{
		{Name: " lint ", Command: " pnpm lint && pnpm tsc "},
		{Name: "test", Command: "pnpm test:unit {args}"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	want := []store.Check{{Name: "lint", Command: "pnpm lint && pnpm tsc"}, {Name: "test", Command: "pnpm test:unit {args}"}}
	if !slices.Equal(added.Checks, want) {
		t.Errorf("added checks %+v; want them trimmed: %+v", added.Checks, want)
	}
}
