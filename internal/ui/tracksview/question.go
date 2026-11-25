package tracksview

import (
	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/ui/source"
)

// question is what Station asks before ending, archiving or derailing a
// track, or when resuming one finds a worktree gone.
type question struct {
	id, name string // the track's
	number   int    // the track's window number, for askEnd
	kind     asked
	lines    []string // the work that would be lost, or the missing worktrees
}

// matches reports whether q refers to t.
func (q question) matches(t source.Track) bool {
	if q.id != "" {
		return t.ID == q.id
	}
	return t.ID == "" && t.Number == q.number && t.Name == q.name
}

// validFor reports whether q still applies to t.
func (q question) validFor(t source.Track) bool {
	if !q.matches(t) || t.Draft != nil {
		return false
	}
	switch q.kind {
	case askEnd:
		return t.Open()
	case askRecreate:
		return !t.Open() && !t.Archived && t.Status != track.Closed
	case askArchive:
		return !t.Open() && !t.Archived
	case askDerail:
		return !t.Open()
	}
	return false
}

type asked int

const (
	askEnd asked = iota
	askRecreate
	askArchive
	askDerail
)

// enterConfirms says Enter answers yes. Losing work, derailing and a
// worktree that's gone take y, not the Enter that resumes.
func (q question) enterConfirms() bool {
	return q.kind == askEnd || q.kind == askArchive && len(q.lines) == 0
}

// confirm does what q asked about.
func (m Model) confirm(q question) (Model, tea.Cmd) {
	switch q.kind {
	case askRecreate:
		return m.startResume(q.id, q.name, true)
	case askArchive:
		return m, m.archive(q)
	case askDerail:
		return m, m.derail(q)
	}
	return m, m.endTrack(q.number, q.name)
}
