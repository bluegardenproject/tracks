package tracks

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/track"
)

// SeePRs records that track id's agent opened the pull requests at
// urls. A PR already known stays as it is, and a Review track's
// reviewed PR isn't one of its own.
func (s *Service) SeePRs(ctx context.Context, id string, urls []string) error {
	if len(urls) == 0 {
		return nil
	}
	t, err := s.Store.Track(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return Problem("That track is gone.")
	} else if err != nil {
		return err
	}
	echo := &echoes{s: s}
	for _, u := range urls {
		pr, ok := track.ParsePR(u)
		if !ok || reviewed(t, pr) {
			continue
		}
		added, err := s.Store.AddPR(ctx, id, pr, s.now())
		if err != nil {
			return err
		}
		// Its side track's PR, announced: the side track's notified.
		if added && !echo.of(ctx, id, pr.URL) {
			s.notify(prNotice(id, t.Name, pr, ""))
		}
	}
	return nil
}

// reviewed reports whether pr is the one Review track t reviews.
func reviewed(t track.Track, pr track.PR) bool {
	r, ok := track.ParsePR(t.ReviewRef)
	return t.Kind == track.Review && ok && r.URL == pr.URL
}

// PRHolder is another track that already owns or watches a PR.
type PRHolder struct {
	TrackID string       `json:"track_id"`
	Name    string       `json:"name"`
	Role    track.PRRole `json:"role"`
}

// AttachResult is the outcome of AttachPR.
type AttachResult struct {
	PR              track.PR   `json:"pr"`
	AlreadyOwn      bool       `json:"already_own,omitempty"`
	AlreadyAttached bool       `json:"already_attached,omitempty"`
	Others          []PRHolder `json:"others,omitempty"`
}

// Message formats r as a one-line summary for the caller.
func (r AttachResult) Message() string {
	name := prName(r.PR)
	switch {
	case r.AlreadyOwn:
		return name + " is already this track's own PR; nothing changed."
	case r.AlreadyAttached:
		return name + " is already attached to this track."
	}
	msg := "Attached " + name
	if r.PR.State.Settled() {
		msg += " (already " + string(r.PR.State) + ")"
	}
	if len(r.Others) > 0 {
		parts := make([]string, len(r.Others))
		for i, o := range r.Others {
			if o.Role == track.PRAttached {
				parts[i] = "also watched by " + o.Name
			} else {
				parts[i] = "owned by " + o.Name
			}
		}
		msg += " (" + strings.Join(parts, ", ") + ")"
	}
	return msg + "."
}

// AttachPR attaches the pull request at rawURL to track id for
// read-only monitoring. It refuses URLs that aren't GitHub PRs or that
// gh can't read. Attaching a PR the track already owns or watches
// changes nothing.
func (s *Service) AttachPR(ctx context.Context, id, rawURL string) (AttachResult, error) {
	t, err := s.Store.Track(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return AttachResult{}, Problem("That track is gone.")
	} else if err != nil {
		return AttachResult{}, err
	}
	if !t.Open() {
		return AttachResult{}, Problem(t.Name + " has ended.")
	}
	pr, ok := track.ParsePR(strings.TrimSpace(rawURL))
	if !ok {
		return AttachResult{}, Problem(fmt.Sprintf("%q isn't a GitHub pull request URL.", rawURL))
	}
	for _, existing := range t.PRs {
		if existing.URL == pr.URL {
			if existing.Attached() {
				return AttachResult{PR: existing, AlreadyAttached: true}, nil
			}
			return AttachResult{PR: existing, AlreadyOwn: true}, nil
		}
	}
	if s.GitHub == nil {
		return AttachResult{}, Problem("GitHub isn't configured.")
	}
	ans, err := s.GitHub.Poll(ctx, Query{PRs: []track.PR{pr}})
	if errors.Is(err, ErrNoGH) {
		return AttachResult{}, Problem(ErrNoGH.Error())
	}
	f, ok := ans.PRs[pr.URL]
	if !ok {
		if err != nil {
			return AttachResult{}, Problem(fmt.Sprintf("Couldn't read %s: %v", prName(pr), err))
		}
		return AttachResult{}, Problem(fmt.Sprintf("Couldn't read %s on GitHub.", prName(pr)))
	}
	now := s.now()
	attached := f.PR
	attached.Role = track.PRAttached
	attached.CheckedAt = now
	if _, err := s.Store.AddPR(ctx, id, attached, now); err != nil {
		return AttachResult{}, err
	}
	if !attached.State.Settled() {
		_, _ = s.Store.SavePRHealth(ctx, id, attached.URL, attached.Health)
		_, _, _ = s.Store.SavePRThreads(ctx, id, attached.URL, s.waiting(f))
	}
	var others []PRHolder
	if holders, err := s.Store.PRTracks(ctx, attached.URL); err == nil {
		for _, h := range holders {
			if h.TrackID == id {
				continue
			}
			other, err := s.Store.Track(ctx, h.TrackID)
			if err != nil {
				continue
			}
			role := h.Role
			if role == "" {
				role = track.PROwn
			}
			others = append(others, PRHolder{TrackID: other.ID, Name: shown(other), Role: role})
		}
	}
	return AttachResult{PR: attached, Others: others}, nil
}

// DetachPR removes an attached pull request at rawURL from track id.
// A track's own PR cannot be detached.
func (s *Service) DetachPR(ctx context.Context, id, rawURL string) (track.PR, error) {
	t, err := s.Store.Track(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return track.PR{}, Problem("That track is gone.")
	} else if err != nil {
		return track.PR{}, err
	}
	pr, ok := track.ParsePR(strings.TrimSpace(rawURL))
	if !ok {
		return track.PR{}, Problem(fmt.Sprintf("%q isn't a GitHub pull request URL.", rawURL))
	}
	for _, existing := range t.PRs {
		if existing.URL != pr.URL {
			continue
		}
		if !existing.Attached() {
			return track.PR{}, Problem(fmt.Sprintf("%s is this track's own PR and can't be detached.", prName(existing)))
		}
		if _, err := s.Store.DeletePR(ctx, id, existing.URL); err != nil {
			return track.PR{}, err
		}
		return existing, nil
	}
	return track.PR{}, Problem(fmt.Sprintf("%s isn't attached to this track.", prName(pr)))
}

// takeOverPR validates rawURL for a side track taking over an existing
// PR: it checks that gh can read it, refuses fork PRs and settled PRs,
// matches it to one of t's repos, and sets that repo's Branch and Base
// to the PR's so Worktrees.Add checks out the PR's branch directly.
func (s *Service) takeOverPR(ctx context.Context, t *track.Track, rawURL string) (*PRFacts, string, error) {
	pr, ok := track.ParsePR(strings.TrimSpace(rawURL))
	if !ok {
		return nil, "", Problem(fmt.Sprintf("%q isn't a GitHub pull request URL.", rawURL))
	}
	if s.GitHub == nil {
		return nil, "", Problem("GitHub isn't configured.")
	}
	ans, err := s.GitHub.Poll(ctx, Query{PRs: []track.PR{pr}})
	if errors.Is(err, ErrNoGH) {
		return nil, "", Problem(ErrNoGH.Error())
	}
	f, ok := ans.PRs[pr.URL]
	if !ok {
		if err != nil {
			return nil, "", Problem(fmt.Sprintf("Couldn't read %s: %v", prName(pr), err))
		}
		return nil, "", Problem(fmt.Sprintf("Couldn't read %s on GitHub.", prName(pr)))
	}
	if f.IsFork {
		return nil, "", Problem(fmt.Sprintf("%s is from a fork: taking over fork PRs isn't supported yet.", prName(pr)))
	}
	if f.State.Settled() {
		return nil, "", Problem(fmt.Sprintf("%s is already %s.", prName(pr), f.State))
	}
	if f.Health.HeadBranch == "" {
		return nil, "", Problem(fmt.Sprintf("Couldn't read the head branch of %s.", prName(pr)))
	}
	for i, r := range t.Repos {
		repo, err := s.gitHubRepo(ctx, r.Path)
		if errors.Is(err, ErrNoGH) {
			return nil, "", Problem(ErrNoGH.Error())
		}
		if err != nil {
			continue
		}
		if strings.EqualFold(repo, pr.Repo) {
			t.Repos[i].Branch = f.Health.HeadBranch
			if f.Health.Base != "" {
				t.Repos[i].Base = f.Health.Base
			}
			return &f, r.Name, nil
		}
	}
	return nil, "", Problem(fmt.Sprintf("%s is in %s, which isn't among this track's repos. Pass --repo to name it.", prName(pr), pr.Repo))
}
