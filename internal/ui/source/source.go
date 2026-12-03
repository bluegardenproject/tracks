// Package source is where screens get their data from. Screens depend
// on Source only; Daemon reads the tracks from the daemon.
package source

import (
	"cmp"
	"context"
	"time"

	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/decision"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/tracks"
)

// Track is what screens show about a track.
type Track struct {
	ID string
	// Number is the track's window index, as the footer and keys use
	// it; 0 for an ended track, which has no window.
	Number int
	// Name is the window's name, the slug; Title the name the user
	// typed, "" for none.
	Name, Title string
	Kind        string
	Status      track.Status
	// Removable says Archive would remove worktrees and branches: the
	// track ended, has worktrees, and Archive hasn't removed them yet.
	Removable bool
	Archived  bool // taken out of Station
	// Parent is the name of the track it was started from, "" for none
	// or once that track is deleted; ParentID is its ID.
	Parent, ParentID string
	// Side is a side track's handle on its main track's relay (the
	// track Parent names), "" for every other track.
	Side string
	// Under says the Station draws t under its main track.
	Under bool
	// Unfolded says t is a main track whose side tracks Station shows
	// all of, not only those running or waiting.
	Unfolded bool
	Repos    []Repo
	// Engine is the agent CLI, Model its model; Session is the agent's
	// session ID, which resumes it.
	Engine, Model, Session string
	Created                time.Time
	PRs                    []PR // in the order they were found
	// PRStatus is where the PRs are; track.NoPRs without any.
	PRStatus track.Status
	// Failures are its server and setup errors, until dismissed;
	// FailureStatus their badge, track.NoErrors without any.
	Failures      []track.Failure
	FailureStatus track.Status
	// DecisionStatus is its open decisions' badge, no label for none.
	DecisionStatus track.Status
	// Draft is set on a creation that failed, kept to start again; the
	// rest is what was asked for.
	Draft *Draft
}

// Draft is why a creation failed, and the prompt it had.
type Draft struct{ Error, Prompt string }

// Repo is one repository of a track; Path is its worktree, or the
// primary checkout for a track without worktrees. Removed says Archive
// removed the worktree and branch; Path is empty then.
type Repo struct {
	Name    string
	Branch  string
	Path    string
	Removed bool
}

// PR is a track's pull request; Repo is <owner>/<name>.
type PR struct {
	Repo     string
	Number   int
	State    string // open, draft, merged, closed
	URL      string
	Attached bool
}

// MainPR is the own PR that stands for t: the first one still open,
// else the last own one found. Attached PRs are ignored.
func (t Track) MainPR() (PR, bool) {
	var last PR
	var hasOwn bool
	for _, p := range t.PRs {
		if p.Attached {
			continue
		}
		if p.State == string(track.PROpen) || p.State == string(track.PRDraft) {
			return p, true
		}
		last, hasOwn = p, true
	}
	return last, hasOwn
}

// Source lists Station's tracks, and the filter they're under.
type Source interface {
	Tracks(ctx context.Context) ([]Track, track.Filter, error)
}

// Removed reports whether Archive removed t's worktrees.
func (t Track) Removed() bool {
	for _, r := range t.Repos {
		if r.Removed {
			return true
		}
	}
	return false
}

// Shown is what t is called in Station: the name the user typed, or
// the slug.
func (t Track) Shown() string { return cmp.Or(t.Title, t.Name) }

// Open reports whether t has a window.
func (t Track) Open() bool {
	return t.Status != track.Done && t.Status != track.Closed && t.Status != track.Draft
}

// Daemon reads the tracks from the daemon, with Station.
type Daemon struct {
	Station func(ctx context.Context) ([]tracks.Listed, track.Filter, error)
}

// Tracks lists Station's tracks, under its filter when one is on, in
// the order they were created.
func (d Daemon) Tracks(ctx context.Context) ([]Track, track.Filter, error) {
	listed, f, err := d.Station(ctx)
	if err != nil {
		return nil, f, err
	}
	out := make([]Track, len(listed))
	for i, l := range listed {
		repos := make([]Repo, len(l.Repos))
		for j, r := range l.Repos {
			repos[j] = Repo{Name: r.Name, Branch: r.Branch, Path: r.Dir()}
			if l.Cleaned() && r.Worktree != "" {
				repos[j].Path, repos[j].Removed = "", true
			}
		}
		prs := make([]PR, len(l.PRs))
		for j, p := range l.PRs {
			prs[j] = PR{Repo: p.Repo, Number: p.Number, State: string(p.State), URL: p.URL, Attached: p.Attached()}
		}
		engine := l.Engine
		if e, ok := agents.ByID(l.Engine); ok {
			engine = e.Name
		}
		out[i] = Track{ID: l.ID, Number: l.Number, Name: l.Name, Title: l.Title, Kind: string(l.Kind), Status: l.Status(),
			Removable: !l.Open() && l.Kind.Worktrees() && !l.Cleaned(), Archived: l.Archived(), Repos: repos,
			Engine: engine, Model: l.Model, Session: l.Session, Created: l.CreatedAt, PRs: prs, PRStatus: track.PRStatus(l.PRs),
			Failures: l.Failures, FailureStatus: track.FailureStatus(l.Failures), Parent: l.ParentName,
			ParentID: l.Parent, Side: l.Side, DecisionStatus: decision.Status(l.Decisions), Unfolded: l.Unfolded}
		if l.Draft != nil {
			out[i].Draft = &Draft{Error: l.Draft.Error, Prompt: l.Draft.Request.Prompt}
		}
	}
	return out, f, nil
}
