package cli

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/internal/tracks"
)

func TestCheckArgs(t *testing.T) {
	for _, c := range []struct {
		args    []string
		dash    int
		name    string
		rest    []string
		problem bool
	}{
		{nil, -1, "", nil, false},
		{[]string{"test"}, -1, "test", []string{}, false},
		{[]string{"test", "-run", "X"}, 1, "test", []string{"-run", "X"}, false},
		{[]string{"test"}, 1, "test", []string{}, false},
		{[]string{"x"}, 0, "", []string{"x"}, false},
		{[]string{"test", "x"}, -1, "", nil, true},
		{[]string{"test", "lint", "x"}, 2, "", nil, true},
	} {
		name, rest, err := checkArgs(c.args, c.dash)
		if (err != nil) != c.problem || name != c.name || !slices.Equal(rest, c.rest) {
			t.Errorf("checkArgs(%q, %d) = %q, %q, %v", c.args, c.dash, name, rest, err)
		}
	}
}

func TestFormatChecks(t *testing.T) {
	results := []tracks.CheckResult{
		{Repo: "api", Name: "lint", Command: "pnpm lint", State: tracks.CheckPassed, Took: 1500 * time.Millisecond, Log: "/l/lint.log"},
		{Repo: "api", Name: "test", Command: "pnpm test 'a.ts'", State: tracks.CheckFailed, Code: 1, Took: 125 * time.Second,
			Tail: []string{"FAIL a.ts", "1 failed"}, Log: "/l/test.log", Joined: true},
		{Repo: "api", Name: "e2e", Command: "pnpm e2e", State: tracks.CheckTimedOut, Took: 30 * time.Minute, Log: "/l/e2e.log"},
	}
	want := "Check lint in api: passed in 2s\n$ pnpm lint\n(no output)\n--- full log: /l/lint.log\n" +
		"\nCheck test in api: failed (exit 1) after 2m5s; its pane stays open\nIt was already running; this waited for that run.\n" +
		"$ pnpm test 'a.ts'\n--- its last 2 lines ---\nFAIL a.ts\n1 failed\n--- full log: /l/test.log\n" +
		"\nCheck e2e in api: timed out after 30m, so Tracks stopped it\n$ pnpm e2e\n(no output)\n--- full log: /l/e2e.log\n"
	if got := formatChecks(results); got != want {
		t.Errorf("formatChecks =\n%s\nwant\n%s", got, want)
	}
	if got := failedChecks(results); !slices.Equal(got, []string{"test in api", "e2e in api"}) {
		t.Errorf("failedChecks = %q", got)
	}
}

func TestListChecks(t *testing.T) {
	var out bytes.Buffer
	if err := listChecks(&out, []tracks.RepoCheck{
		{Repo: "api", Name: "lint", Command: "pnpm lint"},
		{Repo: "api", Name: "test", Command: "pnpm test {args}", TakesArgs: true},
	}); err != nil {
		t.Fatal(err)
	}
	want := "lint (api, takes no arguments): pnpm lint\ntest (api, takes arguments at {args}): pnpm test {args}\n"
	if out.String() != want {
		t.Errorf("listChecks printed %q; want %q", out.String(), want)
	}
	out.Reset()
	if err := listChecks(&out, nil); err != nil || !strings.Contains(out.String(), "Repositories tab") {
		t.Errorf("no checks: %q, %v", out.String(), err)
	}
}
