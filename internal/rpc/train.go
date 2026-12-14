package rpc

import "context"

// TrainStart starts a plugin train; TrainList lists a track's trains;
// TrainEnd ends one of them.
const (
	TrainStart = "train-start"
	TrainList  = "train-list"
	TrainEnd   = "train-end"
	// TrainKinds lists the plugin trains a track can start.
	TrainKinds = "train-kinds"
	// TrainHint is what a hook asks when a track's agent calls an MCP tool.
	TrainHint = "train-hint"
	// Signals is what a track's Platform shows under Signals.
	Signals = "signals"
)

// TrainStartParams starts a train of Kind with Task on track ID.
type TrainStartParams struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Task string `json:"task"`
	// Title names what the train is for; "" for none.
	Title string `json:"title,omitempty"`
	// PR is a pull request link the train runs on the head of; "" for none.
	PR string `json:"pr,omitempty"`
}

// TrainStartResult is the train TrainStart started.
type TrainStartResult struct {
	Handle string `json:"handle"`
	Kind   string `json:"kind"`
	Engine string `json:"engine"`
}

// TrainListParams names the track whose trains to list.
type TrainListParams struct {
	ID string `json:"id"`
}

// Train is one of a track's trains, as tracks train list shows it.
type Train struct {
	Handle string `json:"handle"`
	// Label is how people see it: [plugin] title, its handle for a
	// train from no plugin.
	Label string `json:"label,omitempty"`
	Agent string `json:"agent"`
	// Engine is the agent CLI and model it runs on, "" when unknown.
	Engine string `json:"engine,omitempty"`
	// Target is the checkout a reviewer reviews, "" for another train.
	Target string `json:"target,omitempty"`
	// Status and Outcome are badge labels; Outcome "" for none.
	// StatusID and OutcomeID name them, for drawing their badges.
	Status    string `json:"status"`
	Outcome   string `json:"outcome,omitempty"`
	StatusID  string `json:"status_id,omitempty"`
	OutcomeID string `json:"outcome_id,omitempty"`
	// Held says a message of its waits for the track's pointer, held
	// back.
	Held bool `json:"held,omitempty"`
}

// TrainListResult is a track's trains.
type TrainListResult struct {
	Trains []Train `json:"trains"`
}

// TrainEndParams names the train to end, by its track and handle.
type TrainEndParams struct {
	ID     string `json:"id"`
	Handle string `json:"handle"`
}

// TrainStart starts a plugin train of kind with task on track id, titled
// title when that isn't "", on the head of the pull request pr when that
// isn't "".
func (c Client) TrainStart(ctx context.Context, id, kind, task, title, pr string) (TrainStartResult, error) {
	var r TrainStartResult
	return r, c.Call(ctx, TrainStart, TrainStartParams{ID: id, Kind: kind, Task: task, Title: title, PR: pr}, &r, nil)
}

// TrainList is track id's trains.
func (c Client) TrainList(ctx context.Context, id string) ([]Train, error) {
	var r TrainListResult
	return r.Trains, c.Call(ctx, TrainList, TrainListParams{ID: id}, &r, nil)
}

// TrainEnd ends track id's train handle.
func (c Client) TrainEnd(ctx context.Context, id, handle string) error {
	return c.Call(ctx, TrainEnd, TrainEndParams{ID: id, Handle: handle}, nil, nil)
}

// PRSignal is a PR with open comments, as Signals shows it: Index is
// its button's, for Action.
type PRSignal struct {
	Index  int    `json:"index"`
	PR     string `json:"pr"`
	Action string `json:"action"`
	URL    string `json:"url,omitempty"`
	Sent   bool   `json:"sent,omitempty"`
}

// WatchedPRSignal is an open attached PR shown under Signals.
type WatchedPRSignal struct {
	PR  string `json:"pr"`
	URL string `json:"url"`
}

// DecisionSignal is an open decision, as Signals shows it.
type DecisionSignal struct {
	Number   int64  `json:"number"`
	Question string `json:"question"`
}

// SignalsResult is a track's Signals: its open decisions first.
type SignalsResult struct {
	Decisions []DecisionSignal  `json:"decisions,omitempty"`
	PRs       []PRSignal        `json:"prs"`
	Watching  []WatchedPRSignal `json:"watching,omitempty"`
	RelayNew  int               `json:"relay_new"`
	Held      bool              `json:"held,omitempty"`
}

// Signals are track id's Signals.
func (c Client) Signals(ctx context.Context, id string) (SignalsResult, error) {
	var r SignalsResult
	return r, c.Call(ctx, Signals, TrainListParams{ID: id}, &r, nil)
}

// TrainKind is a plugin train a track can start, as train_kinds shows it.
type TrainKind struct {
	// Name is <plugin>/<train>, what train_start takes.
	Name string `json:"name"`
	// Plugin is the plugin as people see it.
	Plugin    string `json:"plugin"`
	Lifecycle string `json:"lifecycle,omitempty"`
	// RequiresMCP are the MCP servers its plugin requires.
	RequiresMCP []string `json:"requires_mcp,omitempty"`
}

// TrainKindsResult are the plugin trains that can be started now.
type TrainKindsResult struct {
	Kinds []TrainKind `json:"kinds"`
}

// TrainKinds are the plugin trains track id can start, read live from
// the enabled, approved plugins.
func (c Client) TrainKinds(ctx context.Context, id string) ([]TrainKind, error) {
	var r TrainKindsResult
	return r.Kinds, c.Call(ctx, TrainKinds, TrainListParams{ID: id}, &r, nil)
}

// TrainHintParams is an MCP tool call by the agent of track ID: Session
// and Agent name who made it, "" for the main agent.
type TrainHintParams struct {
	ID      string `json:"id"`
	Tool    string `json:"tool"`
	Session string `json:"session,omitempty"`
	Agent   string `json:"agent,omitempty"`
}

// TrainHintResult is the hint for the call, "" for none.
type TrainHintResult struct {
	Hint string `json:"hint,omitempty"`
}

// TrainHint is the hint to give track id's agent for calling tool.
func (c Client) TrainHint(ctx context.Context, p TrainHintParams) (string, error) {
	var r TrainHintResult
	return r.Hint, c.Call(ctx, TrainHint, p, &r, nil)
}
