package cli

import (
	"context"
	"io"
	"log"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/daemon"
	"github.com/bluegardenproject/tracks/internal/mergeplan"
	"github.com/bluegardenproject/tracks/internal/review"
	"github.com/bluegardenproject/tracks/internal/rpc"
	"github.com/bluegardenproject/tracks/internal/settings"
	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/tracks"
	"github.com/bluegardenproject/tracks/internal/watermark"
)

type fakePRGitHub struct {
	commentBody  string
	replyThread  string
	replyBody    string
	replyResolve bool
}

func (f *fakePRGitHub) Poll(context.Context, tracks.Query) (tracks.Answer, error) {
	return tracks.Answer{}, nil
}
func (f *fakePRGitHub) RepoOf(context.Context, string) (string, error) { return "", nil }
func (f *fakePRGitHub) ReviewPR(context.Context, track.PR) (review.PR, string, []string, error) {
	return review.PR{}, "", nil, nil
}
func (f *fakePRGitHub) PRTitle(context.Context, track.PR) (string, error) { return "", nil }
func (f *fakePRGitHub) PRComment(_ context.Context, _ track.PR, body string) (string, error) {
	f.commentBody = body
	return "https://github.com/acme/api/pull/7#issuecomment-1", nil
}
func (f *fakePRGitHub) PRReply(_ context.Context, threadID, body string, resolve bool) (string, error) {
	f.replyThread = threadID
	f.replyBody = body
	f.replyResolve = resolve
	return "https://github.com/acme/api/pull/7#discussion_r2", nil
}
func (f *fakePRGitHub) MergePR(context.Context, string, mergeplan.Method, string) error { return nil }

func TestPRCLI(t *testing.T) {
	ctx := context.Background()
	paths := tempTracks(t)
	t.Setenv("TRACKS_SOCKET_DIR", "")
	t.Setenv(agents.TokenEnv, "")
	st, err := store.Open(ctx, paths.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	gh := &fakePRGitHub{}
	done := make(chan error, 1)
	go func() {
		done <- daemon.Run(context.Background(), daemon.Config{
			Paths: paths, Version: "v-test", Session: sessionName, Tmux: liveTmux{}, Home: os.Getenv("HOME"),
			Log: log.New(io.Discard, "", 0), Every: time.Hour, PollEvery: time.Hour,
			Tracks: &tracks.Service{Store: st, Windows: noWindows{}, GitHub: gh, SocketDir: paths.DataDir, BinDir: paths.BinDir,
				Socket: paths.Socket, Settings: func() (settings.Settings, error) { return settings.Settings{}, nil }},
		})
	}()
	client := rpc.Client{Socket: paths.Socket}
	t.Cleanup(func() {
		_ = client.Shutdown(context.Background())
		<-done
	})
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if _, err := client.Ping(context.Background()); err == nil {
			break
		}
	}

	// Comment via --body.
	var out strings.Builder
	root := newRoot("v-test")
	root.SetArgs([]string{"pr", "comment", "https://github.com/acme/api/pull/7", "--body", "Addressed."})
	root.SetOut(&out)
	if err := root.ExecuteContext(ctx); err != nil {
		t.Fatalf("pr comment: %v", err)
	}
	if strings.TrimSpace(out.String()) != "https://github.com/acme/api/pull/7#issuecomment-1" {
		t.Errorf("comment output = %q", out.String())
	}
	if gh.commentBody != "Addressed.\n\n"+watermark.Marker {
		t.Errorf("comment body = %q", gh.commentBody)
	}

	// Reply via stdin with --resolve.
	out.Reset()
	root = newRoot("v-test")
	root.SetArgs([]string{"pr", "reply", "PRRT_abc", "--resolve"})
	root.SetIn(strings.NewReader("Fixed."))
	root.SetOut(&out)
	if err := root.ExecuteContext(ctx); err != nil {
		t.Fatalf("pr reply: %v", err)
	}
	if strings.TrimSpace(out.String()) != "https://github.com/acme/api/pull/7#discussion_r2" {
		t.Errorf("reply output = %q", out.String())
	}
	if gh.replyThread != "PRRT_abc" || gh.replyBody != "Fixed.\n\n"+watermark.Marker || !gh.replyResolve {
		t.Errorf("reply = (%q, %q, resolve=%v)", gh.replyThread, gh.replyBody, gh.replyResolve)
	}

	// Refused under review marker.
	t.Setenv(review.EnvMarker, "1")
	root = newRoot("v-test")
	root.SetArgs([]string{"pr", "comment", "https://github.com/acme/api/pull/7", "--body", "No."})
	root.SetOut(io.Discard)
	if err := root.ExecuteContext(ctx); err == nil {
		t.Error("pr comment succeeded under TRACKS_REVIEWING")
	}
}
