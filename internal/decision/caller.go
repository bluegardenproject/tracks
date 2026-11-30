package decision

import "errors"

// ErrNotUI refuses an answer that didn't come from Tracks' UI.
var ErrNotUI = errors.New("only the user answers a decision, in the Relay Station")

// Caller is who called the daemon to answer: its token, when it's an
// agent's (tracks mcp), and its process and the ones above it, its own
// first, up to the first process that has no parent known.
type Caller struct {
	Token string
	Chain []int
}

// CheckCaller says whether c may answer, nil when it may: Tracks' UI
// answers from a popup over the user's tmux client (the Relay Station),
// which runs on the Tracks tmux server, server, outside every pane. So
// c's chain reaches server, and no process on the way is one of panes,
// the PIDs of the panes' first processes: an agent's call, CLI or MCP,
// runs under its pane, and a process that left its pane's tree, as a
// double fork does, never reaches the server. An agent's token refuses
// outright.
func CheckCaller(c Caller, server int, panes map[int]bool) error {
	if c.Token != "" || server <= 1 || len(c.Chain) == 0 {
		return ErrNotUI
	}
	for _, pid := range c.Chain {
		switch {
		case pid == server:
			return nil
		case panes[pid] || pid <= 1:
			return ErrNotUI
		}
	}
	return ErrNotUI
}
