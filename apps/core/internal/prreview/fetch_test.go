package prreview

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestFetchDefaultAuth(t *testing.T) {
	s := newSandbox(t)
	s.gh(viewJSON(head1, 2), diffTwo)
	change, rev, err := Fetch(context.Background(), prURL, "")
	if err != nil || change != diffTwo || rev != head1 {
		t.Fatalf("got %q %q %v", change, rev, err)
	}
	want := []string{
		"pr view " + prURL + " --json headRefOid,changedFiles,url",
		"pr diff " + prURL + " --color never",
		"pr view " + prURL + " --json headRefOid,changedFiles,url",
	}
	got := s.ghLines()
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("gh ran %q, want %q", got, want)
	}
	env := s.read("gh.env")
	for _, name := range []string{"GH_TOKEN", "GITHUB_TOKEN", "GH_HOST", "TRACKS_ID", "TRACKS_RELAY_TOKEN"} {
		if hasEnv(env, name) {
			t.Errorf("gh inherited %s", name)
		}
	}
	if strings.Contains(env, "poison") {
		t.Errorf("gh saw a poisoned variable:\n%s", env)
	}
	for _, name := range []string{"HOME", "PATH", "GH_PROMPT_DISABLED", "NO_COLOR"} {
		if !hasEnv(env, name) {
			t.Errorf("gh lacks %s", name)
		}
	}
	if cwd, _ := os.Getwd(); strings.TrimSpace(s.read("gh.cwd")) == cwd {
		t.Error("gh ran in the caller's working directory")
	}
}

func TestFetchWithOnePasswordToken(t *testing.T) {
	s := newSandbox(t)
	s.gh(viewJSON(head1, 1), diffOne)
	s.install("op", `echo "$*" >> "$HOME/op.args"; env | sort > "$HOME/op.env"; printf 'ghp_secretvalue123'`)
	change, rev, err := Fetch(context.Background(), prURL, "op://Dev/GitHub/token")
	if err != nil || change != diffOne || rev != head1 {
		t.Fatalf("got %q %q %v", change, rev, err)
	}
	if got := strings.TrimSpace(s.read("op.args")); got != "read --no-newline op://Dev/GitHub/token" {
		t.Errorf("op ran %q", got)
	}
	if env := s.read("gh.env"); !strings.Contains(env, "GH_TOKEN=ghp_secretvalue123\n") || hasEnv(env, "GITHUB_TOKEN") {
		t.Errorf("gh environment is wrong:\n%s", env)
	}
	if hasEnv(s.read("op.env"), "GH_TOKEN") || strings.Contains(s.read("op.env"), "poison") {
		t.Errorf("op inherited GitHub credentials:\n%s", s.read("op.env"))
	}
	if strings.Contains(s.read("gh.args"), "ghp_secretvalue123") || strings.Contains(s.read("op.args"), "ghp_secretvalue123") {
		t.Error("the token reached an argument vector")
	}
}

func TestFetchRejectsBeforeRunningAnything(t *testing.T) {
	s := newSandbox(t)
	s.gh(viewJSON(head1, 1), diffOne)
	s.install("op", `touch "$HOME/op.ran"`)
	for _, c := range [][2]string{
		{"https://github.com/octo/repo/pull/7/files", ""},
		{prURL, "ghp_abcdefghijklmnopqrstuvwxyz0123456789"},
		{prURL, "op://vault/item"},
	} {
		if _, _, err := Fetch(context.Background(), c[0], c[1]); err == nil {
			t.Errorf("accepted %q %q", c[0], c[1])
		} else if strings.Contains(err.Error(), "ghp_") {
			t.Errorf("error echoes the credential: %v", err)
		}
	}
	if s.exists("gh.args") || s.exists("op.ran") {
		t.Error("a child ran for invalid input")
	}
}

func TestFetchRejectsStaleHead(t *testing.T) {
	s := newSandbox(t)
	s.gh(viewJSON(head1, 1), diffOne)
	s.write("view2.json", viewJSON(head2, 1))
	change, rev, err := Fetch(context.Background(), prURL, "")
	if err == nil || !strings.Contains(err.Error(), "changed while its diff") || change != "" || rev != "" {
		t.Fatalf("got %q %q %v", change, rev, err)
	}
}

func TestFetchRejectsChangedFileCount(t *testing.T) {
	s := newSandbox(t)
	s.gh(viewJSON(head1, 1), diffOne)
	s.write("view2.json", viewJSON(head1, 2))
	if _, _, err := Fetch(context.Background(), prURL, ""); err == nil || !strings.Contains(err.Error(), "changed while its diff") {
		t.Fatalf("got %v", err)
	}
}

func TestFetchRejectsUnusableInput(t *testing.T) {
	big := "diff --git a/big b/big\n" + strings.Repeat("+"+strings.Repeat("x", 99)+"\n", 3000)
	exact := "diff --git a/big b/big\n" + strings.Repeat("+"+strings.Repeat("x", 63)+"\n", 4096)
	exact = exact[:MaxChangeBytes-1] + "\n"
	for name, c := range map[string]struct {
		view, diff, want string
	}{
		"empty":            {viewJSON(head1, 1), "", "empty diff"},
		"blank":            {viewJSON(head1, 1), " \n\n", "empty diff"},
		"oversized":        {viewJSON(head1, 1), big, "exceeds 256 KiB"},
		"fewer files":      {viewJSON(head1, 3), diffTwo, "2 of 3"},
		"more files":       {viewJSON(head1, 1), diffTwo, "2 of 1"},
		"unterminated":     {viewJSON(head1, 1), strings.TrimSuffix(diffOne, "\n"), "incomplete or malformed"},
		"not a diff":       {viewJSON(head1, 1), "hello\n", "incomplete or malformed"},
		"nul byte":         {viewJSON(head1, 1), diffOne + "\x00\n", "incomplete or malformed"},
		"escape":           {viewJSON(head1, 1), diffOne + "+\x1b[31m\n", "control characters"},
		"invalid utf8":     {viewJSON(head1, 1), diffOne + "\xff\n", "incomplete or malformed"},
		"no files":         {viewJSON(head1, 0), diffOne, "unexpected answer"},
		"bad revision":     {viewJSON("main", 1), diffOne, "unexpected answer"},
		"not json":         {"head: abc", diffOne, "unexpected answer"},
		"other pull":       {`{"headRefOid":"` + head1 + `","changedFiles":1,"url":"https://github.com/octo/repo/pull/8"}`, diffOne, "different pull request"},
		"missing url":      {`{"headRefOid":"` + head1 + `","changedFiles":1}`, diffOne, "different pull request"},
		"exactly at limit": {viewJSON(head1, 1), exact, ""},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSandbox(t)
			s.gh(c.view, c.diff)
			change, rev, err := Fetch(context.Background(), prURL, "")
			if c.want == "" {
				if err != nil || len(change) != MaxChangeBytes || rev != head1 {
					t.Fatalf("got %d bytes %q %v", len(change), rev, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.want) || change != "" || rev != "" {
				t.Fatalf("got %q %q %v, want error containing %q", change, rev, err, c.want)
			}
		})
	}
}

func TestFetchNeverLeaksChildOutput(t *testing.T) {
	const secret = "ghp_TOPSECRET0123456789"
	for _, sub := range []string{"view", "diff"} {
		t.Run("gh "+sub, func(t *testing.T) {
			s := newSandbox(t)
			s.gh(viewJSON(head1, 1), diffOne)
			s.write("fail."+sub, "token "+secret+" rejected; run gh auth login\n")
			_, _, err := Fetch(context.Background(), prURL, "")
			if err == nil {
				t.Fatal("no error")
			}
			if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "stdout leak") || strings.Contains(err.Error(), "rejected") {
				t.Errorf("error forwards output: %v", err)
			}
			if !strings.Contains(err.Error(), "gh pr "+sub+" failed") || !strings.Contains(err.Error(), "signed in") {
				t.Errorf("error is not useful: %v", err)
			}
		})
	}
	t.Run("op", func(t *testing.T) {
		s := newSandbox(t)
		s.gh(viewJSON(head1, 1), diffOne)
		s.install("op", `echo "`+secret+`"; echo "`+secret+` in stderr" >&2; exit 1`)
		_, _, err := Fetch(context.Background(), prURL, "op://Dev/GitHub/token")
		if err == nil || strings.Contains(err.Error(), secret) || !strings.Contains(err.Error(), "op read failed") {
			t.Fatalf("got %v", err)
		}
		if s.exists("gh.args") {
			t.Error("gh ran without a token")
		}
	})
	for name, out := range map[string]string{"empty": "", "spaces": "ghp_a b", "newline": "ghp_ab\n", "control": "ghp_\x1b[31m", "non-ascii": "ghp_é"} {
		t.Run("op token "+name, func(t *testing.T) {
			s := newSandbox(t)
			s.gh(viewJSON(head1, 1), diffOne)
			s.write("op.out", out)
			s.install("op", `cat "$HOME/op.out"`)
			_, _, err := Fetch(context.Background(), prURL, "op://Dev/GitHub/token")
			if err == nil || s.exists("gh.args") {
				t.Fatalf("got %v", err)
			}
			if out != "" && strings.Contains(err.Error(), strings.TrimSpace(out)) {
				t.Errorf("error echoes the token: %v", err)
			}
		})
	}
	t.Run("oversized op output", func(t *testing.T) {
		s := newSandbox(t)
		s.gh(viewJSON(head1, 1), diffOne)
		s.install("op", `head -c 9000 /dev/zero | tr '\0' 'a'`)
		if _, _, err := Fetch(context.Background(), prURL, "op://Dev/GitHub/token"); err == nil || s.exists("gh.args") {
			t.Fatalf("got %v", err)
		}
	})
}

func TestFetchMissingTools(t *testing.T) {
	s := newSandbox(t)
	s.only()
	if _, _, err := Fetch(context.Background(), prURL, ""); err == nil || !strings.Contains(err.Error(), "gh was not found") {
		t.Errorf("got %v", err)
	}
	s.gh(viewJSON(head1, 1), diffOne)
	if _, _, err := Fetch(context.Background(), prURL, "op://Dev/GitHub/token"); err == nil || !strings.Contains(err.Error(), "op was not found") {
		t.Errorf("got %v", err)
	}
}

func TestFetchCancellationAndTime(t *testing.T) {
	t.Run("cancel", func(t *testing.T) {
		s := newSandbox(t)
		s.gh(viewJSON(head1, 1), diffOne)
		s.write("hang.diff", "")
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		defer func() { <-done }()
		go func() {
			defer close(done)
			s.started()
			cancel()
		}()
		start := time.Now()
		_, _, err := Fetch(ctx, prURL, "")
		if !errors.Is(err, context.Canceled) || time.Since(start) > 10*time.Second {
			t.Fatalf("got %v after %v", err, time.Since(start))
		}
		if !s.gone("pid") || !s.gone("pid2") {
			t.Error("gh or its child outlived cancellation")
		}
	})
	t.Run("caller deadline", func(t *testing.T) {
		s := newSandbox(t)
		s.gh(viewJSON(head1, 1), diffOne)
		s.write("hang.view", "")
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if _, _, err := Fetch(ctx, prURL, ""); !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "timed out") {
			t.Fatalf("got %v", err)
		}
		if !s.gone("pid") {
			t.Error("the gh child outlived the deadline")
		}
	})
	t.Run("gh bound", func(t *testing.T) {
		s := newSandbox(t)
		defer func(d time.Duration) { ghTimeout = d }(ghTimeout)
		ghTimeout = time.Second
		s.gh(viewJSON(head1, 1), diffOne)
		s.write("hang.view", "")
		if _, _, err := Fetch(context.Background(), prURL, ""); !errors.Is(err, ErrTransient) || !strings.Contains(err.Error(), "gh pr view timed out") {
			t.Fatalf("got %v", err)
		}
		if !s.gone("pid") {
			t.Error("the gh child outlived its bound")
		}
	})
	t.Run("op bound", func(t *testing.T) {
		s := newSandbox(t)
		defer func(d time.Duration) { opTimeout = d }(opTimeout)
		opTimeout = time.Second
		s.gh(viewJSON(head1, 1), diffOne)
		s.install("op", `echo $$ > "$HOME/oppid"; sleep 30 & wait`)
		if _, _, err := Fetch(context.Background(), prURL, "op://Dev/GitHub/token"); err == nil || errors.Is(err, ErrTransient) || !strings.Contains(err.Error(), "op read timed out") {
			t.Fatalf("got %v", err)
		}
		if !s.gone("oppid") || s.exists("gh.args") {
			t.Error("op outlived its bound or gh ran")
		}
	})
	t.Run("whole fetch bound", func(t *testing.T) {
		s := newSandbox(t)
		defer func(d time.Duration) { fetchTimeout = d }(fetchTimeout)
		fetchTimeout = time.Second
		s.gh(viewJSON(head1, 1), diffOne)
		s.write("hang.diff", "")
		if _, _, err := Fetch(context.Background(), prURL, ""); err == nil {
			t.Fatal("no error")
		}
		if !s.gone("pid") {
			t.Error("the gh child outlived the fetch bound")
		}
	})
}
