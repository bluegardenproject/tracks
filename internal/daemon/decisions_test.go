package daemon

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/decision"
	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/rpc"
	"github.com/bluegardenproject/tracks/internal/tmux"
	"github.com/bluegardenproject/tracks/internal/track"
)

// fakeUI puts every caller under the tmux server, as a popup, or under
// an agent's pane.
type fakeUI struct{ underPane bool }

const (
	fakeServer = 900
	fakePane   = 901
)

func (fakeUI) ServerPID() (int, error)            { return fakeServer, nil }
func (fakeUI) ListAllPanes() ([]tmux.Pane, error) { return []tmux.Pane{{PID: fakePane}}, nil }
func (u fakeUI) Ancestors(_ context.Context, pid int) ([]int, error) {
	if u.underPane {
		return []int{pid, fakePane, fakeServer, 1}, nil
	}
	return []int{pid, fakeServer, 1}, nil
}

func TestOnlyTheUIAnswersADecision(t *testing.T) {
	for _, tc := range []struct {
		name    string
		ui      UI
		token   bool
		allowed bool
	}{
		{"a popup on the tmux server", fakeUI{}, false, true},
		{"a process under an agent's pane", fakeUI{underPane: true}, false, false},
		{"an agent's token", fakeUI{}, true, false},
		{"no UI to ask", nil, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := config(t)
			// No sweeps: the track has no window, which one would end,
			// closing its decision.
			c.UI, c.Every = tc.ui, time.Hour
			ctx := context.Background()
			st := c.Tracks.Store
			done := start(t, c)
			t.Cleanup(func() {
				_ = rpc.Client{Socket: c.Paths.Socket}.Shutdown(ctx)
				_ = wait(t, done)
			})
			// After the start, which interrupts the tracks without a window.
			if err := st.AddTrack(ctx, track.Track{ID: "a", Kind: track.Work, Name: "a", Engine: "claude", CreatedAt: time.Now()}); err != nil {
				t.Fatal(err)
			}
			token := agents.NewToken()
			if err := st.SetAgentToken(ctx, "a", agents.HashToken(token)); err != nil {
				t.Fatal(err)
			}
			agent := rpc.Client{Socket: c.Paths.Socket, Token: token}
			d, err := agent.Decide(ctx, "a", decision.Request{Question: "Merge?", Options: []string{"Yes", "No"}})
			if err != nil {
				t.Fatal(err)
			}
			client := rpc.Client{Socket: c.Paths.Socket}
			if tc.token {
				client = agent
			}
			err = client.DecisionAnswer(ctx, "a", d.ID, decision.Answer{Option: "Yes"})
			if tc.allowed != (err == nil) {
				t.Fatalf("answer: %v, want allowed %v", err, tc.allowed)
			}
			msgs, rerr := st.RelayLog(ctx, "a")
			if rerr != nil {
				t.Fatal(rerr)
			}
			answered := false
			for _, m := range msgs {
				answered = answered || m.From == relay.UserHandle && strings.Contains(m.Body, "The user chose: Yes")
			}
			if answered != tc.allowed {
				t.Errorf("the user's answer on the relay: %v, want %v", answered, tc.allowed)
			}
			if !tc.allowed && !strings.Contains(err.Error(), "Only the user answers") && !strings.Contains(err.Error(), "token doesn't open") {
				t.Errorf("refused with %q", err)
			}
		})
	}
}
