package tracks

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/watermark"
)

// MaxPRCommentBody is the maximum byte length of a GitHub PR comment
// body Tracks will post.
const MaxPRCommentBody = 65536

// PRComment posts a watermarked top-level comment on the pull request
// at prURL and returns the comment's URL.
func (s *Service) PRComment(ctx context.Context, prURL, body string) (string, error) {
	if s.GitHub == nil {
		return "", Problem("GitHub isn't configured.")
	}
	pr, ok := track.ParsePR(strings.TrimSpace(prURL))
	if !ok {
		return "", Problem(fmt.Sprintf("%q isn't a GitHub pull request URL.", prURL))
	}
	stamped := watermark.Stamp(body)
	if stamped == "" {
		return "", Problem("The comment is empty.")
	}
	if len(stamped) > MaxPRCommentBody {
		return "", Problem(fmt.Sprintf("The comment is longer than the %d bytes GitHub allows.", MaxPRCommentBody))
	}
	return s.GitHub.PRComment(ctx, pr, stamped)
}

// PRReply posts a watermarked reply on a pull request review thread,
// resolving it when resolve is true, and returns the reply's URL.
func (s *Service) PRReply(ctx context.Context, threadID, body string, resolve bool) (string, error) {
	if s.GitHub == nil {
		return "", Problem("GitHub isn't configured.")
	}
	threadID = strings.TrimSpace(threadID)
	if !validThreadID(threadID) {
		return "", Problem(fmt.Sprintf("%q isn't a review thread ID.", threadID))
	}
	stamped := watermark.Stamp(body)
	if stamped == "" {
		return "", Problem("The reply is empty.")
	}
	if len(stamped) > MaxPRCommentBody {
		return "", Problem(fmt.Sprintf("The reply is longer than the %d bytes GitHub allows.", MaxPRCommentBody))
	}
	return s.GitHub.PRReply(ctx, threadID, stamped, resolve)
}

// validThreadID reports whether id looks like a GitHub GraphQL node ID:
// non-empty, not starting with a flag dash, and holding no whitespace
// or control characters.
func validThreadID(id string) bool {
	if id == "" || strings.HasPrefix(id, "-") {
		return false
	}
	for _, r := range id {
		if r <= 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

const (
	replyThreadMutation = `mutation($thread: ID!, $body: String!) {
  addPullRequestReviewThreadReply(input: {pullRequestReviewThreadId: $thread, body: $body}) {
    comment { url }
  }
}`
	resolveThreadMutation = `mutation($thread: ID!) {
  resolveReviewThread(input: {threadId: $thread}) {
    thread { isResolved }
  }
}`
)

// PRComment stamps body with the Tracks watermark and posts it as a
// top-level comment on pr.
func (g GH) PRComment(ctx context.Context, pr track.PR, body string) (string, error) {
	stamped := watermark.Stamp(body)
	if stamped == "" {
		return "", Problem("The comment is empty.")
	}
	out, err := g.run(ctx, "", "pr", "comment", pr.URL, "--body", stamped)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// PRReply stamps body with the Tracks watermark, posts it as a reply to
// threadID, and resolves the thread when resolve is true.
func (g GH) PRReply(ctx context.Context, threadID, body string, resolve bool) (string, error) {
	stamped := watermark.Stamp(body)
	if stamped == "" {
		return "", Problem("The reply is empty.")
	}
	out, err := g.run(ctx, "", "api", "graphql",
		"-f", "query="+replyThreadMutation,
		"-f", "thread="+threadID,
		"-f", "body="+stamped)
	if err != nil {
		return "", err
	}
	var r struct {
		Data struct {
			AddPullRequestReviewThreadReply struct {
				Comment struct{ URL string } `json:"comment"`
			} `json:"addPullRequestReviewThreadReply"`
		} `json:"data"`
		Errors []struct{ Message string } `json:"errors"`
	}
	if err := json.Unmarshal(out, &r); err != nil {
		return "", fmt.Errorf("gh api graphql: couldn't read the reply's answer: %w", err)
	}
	url := r.Data.AddPullRequestReviewThreadReply.Comment.URL
	if url == "" && len(r.Errors) > 0 {
		return "", fmt.Errorf("gh api graphql: %s", r.Errors[0].Message)
	}
	if resolve {
		if _, err := g.run(ctx, "", "api", "graphql",
			"-f", "query="+resolveThreadMutation,
			"-f", "thread="+threadID); err != nil {
			if url != "" {
				return url, fmt.Errorf("posted %s, but couldn't resolve the thread: %w", url, err)
			}
			return "", fmt.Errorf("posted the reply, but couldn't resolve the thread: %w", err)
		}
	}
	return url, nil
}
