package tracks

import (
	"context"
	"sync"
	"time"

	"github.com/bluegardenproject/tracks/internal/decision"
	"github.com/bluegardenproject/tracks/internal/mergeplan"
	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/track"
)

// Changes tells its subscribers that the tracks changed. The zero value
// is ready to use; a nil one tells nobody.
type Changes struct {
	mu     sync.Mutex
	subs   map[chan struct{}]bool
	closed bool
}

// Subscribe returns a channel that receives once right away and once
// after each change; changes close together arrive as one. It is closed
// by Close. cancel ends the subscription.
func (c *Changes) Subscribe() (changed <-chan struct{}, cancel func()) {
	ch := make(chan struct{}, 1)
	if c == nil {
		close(ch)
		return ch, func() {}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		close(ch)
		return ch, func() {}
	}
	if c.subs == nil {
		c.subs = map[chan struct{}]bool{}
	}
	c.subs[ch] = true
	ch <- struct{}{}
	return ch, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		delete(c.subs, ch)
	}
}

// Notify tells every subscriber that the tracks changed.
func (c *Changes) Notify() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for ch := range c.subs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// Close ends every subscription, and those made later.
func (c *Changes) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for ch := range c.subs {
		close(ch)
	}
	c.subs, c.closed = nil, true
}

// Watched is st, telling changes after each write that changed
// something.
func Watched(st Store, changes *Changes) Store {
	return watched{st, changes}
}

type watched struct {
	Store
	changes *Changes
}

func (w watched) notify(err error) error {
	if err == nil {
		w.changes.Notify()
	}
	return err
}

func (w watched) AddTrack(ctx context.Context, t track.Track) error {
	return w.notify(w.Store.AddTrack(ctx, t))
}

func (w watched) SetFilter(ctx context.Context, f track.Filter) error {
	return w.notify(w.Store.SetFilter(ctx, f))
}

func (w watched) SetUnfolded(ctx context.Context, id string, unfolded bool) error {
	return w.notify(w.Store.SetUnfolded(ctx, id, unfolded))
}

func (w watched) SetState(ctx context.Context, id string, st track.State) error {
	return w.notify(w.Store.SetState(ctx, id, st))
}

func (w watched) DeleteTrack(ctx context.Context, id string) error {
	return w.notify(w.Store.DeleteTrack(ctx, id))
}

func (w watched) Rename(ctx context.Context, id, name string) error {
	return w.notify(w.Store.Rename(ctx, id, name))
}

func (w watched) SetTitle(ctx context.Context, id, title string) error {
	return w.notify(w.Store.SetTitle(ctx, id, title))
}

func (w watched) AddTrackError(ctx context.Context, id string, e track.Failure) error {
	return w.notify(w.Store.AddTrackError(ctx, id, e))
}

// ClearTrackErrors tells only when it cleared some.
func (w watched) ClearTrackErrors(ctx context.Context, id, kind, subject string) (bool, error) {
	found, err := w.Store.ClearTrackErrors(ctx, id, kind, subject)
	if found {
		w.changes.Notify()
	}
	return found, err
}

func (w watched) AddProxyPort(ctx context.Context, port int) error {
	return w.notify(w.Store.AddProxyPort(ctx, port))
}

func (w watched) RemoveProxyPort(ctx context.Context, port int) error {
	return w.notify(w.Store.RemoveProxyPort(ctx, port))
}

func (w watched) SetProxyInput(ctx context.Context, port int, in store.ProxyInput) error {
	return w.notify(w.Store.SetProxyInput(ctx, port, in))
}

func (w watched) SetSetupDone(ctx context.Context, id, name string, done bool) error {
	return w.notify(w.Store.SetSetupDone(ctx, id, name, done))
}

func (w watched) SetBranch(ctx context.Context, id string, position int, branch string) error {
	return w.notify(w.Store.SetBranch(ctx, id, position, branch))
}

func (w watched) AddTrackRepo(ctx context.Context, id string, r track.Repo) error {
	return w.notify(w.Store.AddTrackRepo(ctx, id, r))
}

func (w watched) Promote(ctx context.Context, t track.Track) error {
	return w.notify(w.Store.Promote(ctx, t))
}

func (w watched) SaveDraft(ctx context.Context, d store.Draft) error {
	return w.notify(w.Store.SaveDraft(ctx, d))
}

func (w watched) DeleteDraft(ctx context.Context, id string) (bool, error) {
	deleted, err := w.Store.DeleteDraft(ctx, id)
	if deleted {
		w.changes.Notify()
	}
	return deleted, err
}

func (w watched) AddPR(ctx context.Context, id string, pr track.PR, at time.Time) (bool, error) {
	added, err := w.Store.AddPR(ctx, id, pr, at)
	if added {
		w.changes.Notify()
	}
	return added, err
}

func (w watched) SavePR(ctx context.Context, id string, pr track.PR, at time.Time) (track.PRState, error) {
	was, err := w.Store.SavePR(ctx, id, pr, at)
	if err == nil && was != pr.State {
		w.changes.Notify()
	}
	return was, err
}

func (w watched) DeletePR(ctx context.Context, id, url string) (bool, error) {
	deleted, err := w.Store.DeletePR(ctx, id, url)
	if deleted {
		w.changes.Notify()
	}
	return deleted, err
}

func (w watched) AddRelayMessage(ctx context.Context, id string, m relay.Message) (relay.Message, error) {
	m, err := w.Store.AddRelayMessage(ctx, id, m)
	return m, w.notify(err)
}

// MarkRelayRead tells only when the reader's cursor moved, so a screen
// that marks what it shows, as the Relay Station does, isn't woken by
// its own mark again.
func (w watched) MarkRelayRead(ctx context.Context, id, reader string, upTo int64) (bool, error) {
	moved, err := w.Store.MarkRelayRead(ctx, id, reader, upTo)
	if moved {
		w.changes.Notify()
	}
	return moved, err
}

func (w watched) AddDecision(ctx context.Context, d decision.Decision) (decision.Decision, error) {
	d, err := w.Store.AddDecision(ctx, d)
	return d, w.notify(err)
}

func (w watched) AnswerDecision(ctx context.Context, id int64, a decision.Answer, msg *relay.Message, at time.Time) (decision.Decision, error) {
	d, err := w.Store.AnswerDecision(ctx, id, a, msg, at)
	return d, w.notify(err)
}

func (w watched) WithdrawDecision(ctx context.Context, id int64, at time.Time) error {
	return w.notify(w.Store.WithdrawDecision(ctx, id, at))
}

// CloseDecisions tells only when it closed some.
func (w watched) CloseDecisions(ctx context.Context, id string, at time.Time) (int, error) {
	n, err := w.Store.CloseDecisions(ctx, id, at)
	if n > 0 {
		w.changes.Notify()
	}
	return n, err
}

func (w watched) AddMergePlan(ctx context.Context, p mergeplan.Plan) (mergeplan.Plan, error) {
	p, err := w.Store.AddMergePlan(ctx, p)
	return p, w.notify(err)
}

func (w watched) SaveMergePlan(ctx context.Context, p mergeplan.Plan) error {
	return w.notify(w.Store.SaveMergePlan(ctx, p))
}

// CancelTrackMergePlans tells only when it cancelled some.
func (w watched) CancelTrackMergePlans(ctx context.Context, trackID string, at time.Time) (int, error) {
	n, err := w.Store.CancelTrackMergePlans(ctx, trackID, at)
	if n > 0 {
		w.changes.Notify()
	}
	return n, err
}
