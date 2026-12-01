package tracks

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/watermark"
)

func TestServicePRCommentAndReply(t *testing.T) {
	ctx := context.Background()
	gh := &fakeGitHub{
		commentURL: "https://github.com/acme/api/pull/7#issuecomment-1",
		replyURL:   "https://github.com/acme/api/pull/7#discussion_r2",
	}
	s := &Service{GitHub: gh}

	url, err := s.PRComment(ctx, "https://github.com/acme/api/pull/7", "Looks good.")
	if err != nil {
		t.Fatalf("PRComment: %v", err)
	}
	if url != gh.commentURL {
		t.Errorf("url = %q, want %q", url, gh.commentURL)
	}
	if gh.lastCommentBody != "Looks good.\n\n"+watermark.Marker {
		t.Errorf("body = %q, want stamped", gh.lastCommentBody)
	}

	url, err = s.PRReply(ctx, "PRRT_kwDO123", "Fixed in the latest push.", true)
	if err != nil {
		t.Fatalf("PRReply: %v", err)
	}
	if url != gh.replyURL {
		t.Errorf("url = %q, want %q", url, gh.replyURL)
	}
	if gh.lastReplyBody != "Fixed in the latest push.\n\n"+watermark.Marker || !gh.lastReplyResolve {
		t.Errorf("reply = (%q, resolve=%v), want stamped and resolve=true", gh.lastReplyBody, gh.lastReplyResolve)
	}

	// Validation errors.
	if _, err := s.PRComment(ctx, "not-a-url", "hi"); err == nil {
		t.Error("PRComment accepted a bad URL")
	}
	if _, err := s.PRComment(ctx, "https://github.com/acme/api/pull/7", "   "); err == nil {
		t.Error("PRComment accepted a blank body")
	}
	if _, err := s.PRReply(ctx, "", "hi", false); err == nil {
		t.Error("PRReply accepted an empty thread ID")
	}
	if _, err := s.PRReply(ctx, "-bad", "hi", false); err == nil {
		t.Error("PRReply accepted a dash-prefixed thread ID")
	}
	if _, err := s.PRReply(ctx, "PRRT 123", "hi", false); err == nil {
		t.Error("PRReply accepted a thread ID with whitespace")
	}
	if _, err := s.PRReply(ctx, "PRRT_123", "\n\t", false); err == nil {
		t.Error("PRReply accepted a blank reply")
	}
	if _, err := (&Service{}).PRComment(ctx, "https://github.com/acme/api/pull/7", "hi"); err == nil {
		t.Error("PRComment without GitHub succeeded")
	}
}

func TestGHPRCommentAndReply(t *testing.T) {
	dir := t.TempDir()
	logFile := filepath.Join(dir, "calls.txt")
	t.Setenv("TEST_GH_CALLS", logFile)
	ghBin := filepath.Join(dir, "gh")
	script := `#!/bin/sh
printf 'CALL:' >> "$TEST_GH_CALLS"
for arg in "$@"; do
  printf ' [%s]' "$arg" >> "$TEST_GH_CALLS"
done
printf '\n' >> "$TEST_GH_CALLS"
case "$1" in
pr)
  echo "https://github.com/acme/api/pull/7#issuecomment-42"
  ;;
api)
  echo '{"data":{"addPullRequestReviewThreadReply":{"comment":{"url":"https://github.com/acme/api/pull/7#discussion_r99"}},"resolveReviewThread":{"thread":{"isResolved":true}}}}'
  ;;
esac
`
	if err := os.WriteFile(ghBin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	g := GH{Program: ghBin}
	pr, ok := track.ParsePR("https://github.com/acme/api/pull/7")
	if !ok {
		t.Fatal("ParsePR failed")
	}

	url, err := g.PRComment(context.Background(), pr, "Addressed.")
	if err != nil {
		t.Fatalf("PRComment: %v", err)
	}
	if url != "https://github.com/acme/api/pull/7#issuecomment-42" {
		t.Errorf("PRComment url = %q", url)
	}

	url, err = g.PRReply(context.Background(), "PRRT_abc", "Done.", true)
	if err != nil {
		t.Fatalf("PRReply: %v", err)
	}
	if url != "https://github.com/acme/api/pull/7#discussion_r99" {
		t.Errorf("PRReply url = %q", url)
	}

	raw, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}
	calls := string(raw)
	if !strings.Contains(calls, "[pr] [comment] [https://github.com/acme/api/pull/7] [--body] [Addressed.\n\n"+watermark.Marker+"]") {
		t.Errorf("PRComment call missing stamped body:\n%s", calls)
	}
	if !strings.Contains(calls, "[thread=PRRT_abc] [-f] [body=Done.\n\n"+watermark.Marker+"]") {
		t.Errorf("PRReply call missing stamped body:\n%s", calls)
	}
	if !strings.Contains(calls, "resolveReviewThread") {
		t.Errorf("PRReply with resolve=true did not call resolveReviewThread:\n%s", calls)
	}
}
