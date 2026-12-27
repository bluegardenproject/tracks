package core

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/bluegardenproject/tracks/apps/core/internal/store"
	"github.com/bluegardenproject/tracks/packages/protocol"
)

func TestTeamInterruptedDispatchAndConcurrentDecision(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "team-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	db, err := store.Open(filepath.Join(dir, "core.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	main, child := rand.Text()[:idSize], rand.Text()[:idSize]
	root := protocol.Session{ID: main, StationID: "default", Track: &protocol.Track{ID: "root", Dir: dir}}
	if err := db.AddParticipant(root, "root-key", nil); err != nil {
		t.Fatal(err)
	}
	ledger := &protocol.Team{Main: main, Limit: 3, Budget: 8,
		Assignments: []protocol.Assignment{
			{Brief: protocol.Brief{ID: "first", Role: "train"}, Session: child, State: "running"},
			{Brief: protocol.Brief{ID: "second", Role: "train"}, State: "queued"},
		},
		Messages: []protocol.RelayEvent{{Number: 1, Kind: "decision", To: "user", From: "main", Text: "Continue?", Options: []string{"yes", "no"}}},
	}
	if err := db.EnableTeam(ledger); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveTeam(ledger, 1); err != nil {
		t.Fatal(err)
	}
	s := protocol.Session{ID: child, Main: main, Assignment: "first", StationID: "default"}
	if err := db.AddParticipant(s, "first-key", ledger); err != nil {
		t.Fatal(err)
	}
	c, err := recoverSessions(dir, db)
	if err != nil {
		t.Fatal(err)
	}
	request := func(op string, cmd protocol.TeamCommand) (protocol.Reply, error) {
		return c.call(protocol.Request{Version: protocol.Version, ID: main, Op: op, Team: &cmd})
	}
	decision := protocol.TeamCommand{ReplyTo: 1, Text: "yes"}
	for _, key := range []string{"unknown", "root-key", "first-key"} {
		cmd := decision
		cmd.Key = key
		if _, err := request("team_answer", cmd); err == nil {
			t.Fatal("agent key fell back to a user action")
		}
	}
	if _, err := request("team_dispatch", protocol.TeamCommand{}); err == nil {
		t.Fatal("started work without the Main")
	}
	snapshot, err := request("team_get", protocol.TeamCommand{})
	if err != nil || snapshot.Team.Assignments[0].State != "failed" || snapshot.Team.Assignments[1].State != "queued" {
		t.Fatalf("restart changed queued work or left interrupted work running: %+v %v", snapshot.Team, err)
	}
	if r, err := c.list(); err != nil || len(r.Sessions) != 2 || r.Sessions[0].Decisions+r.Sessions[1].Decisions != 1 {
		t.Fatalf("lost decision: %+v %v", r.Sessions, err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, option := range []string{"yes", "no"} {
		wg.Go(func() {
			cmd := decision
			cmd.Text = option
			_, err := request("team_answer", cmd)
			results <- err
		})
	}
	wg.Go(func() {
		_, err := request("team_cancel", protocol.TeamCommand{Assignment: "second"})
		if err != nil {
			t.Error(err)
		}
	})
	wg.Wait()
	first, second := <-results, <-results
	if (first == nil) == (second == nil) {
		t.Fatalf("expected exactly one decision: %v, %v", first, second)
	}
	if _, err := c.visit(protocol.Request{Op: "end_track", ID: child}); err != nil {
		t.Fatal(err)
	}
	got, err := db.Team(main)
	if err != nil || len(got.Messages) != 2 || got.Assignments[0].Session != "" || got.Assignments[1].State != "cancelled" {
		t.Fatalf("lost concurrent update or release: %+v %v", got, err)
	}
	if counts, err := db.DecisionCounts(); err != nil || len(counts) != 0 {
		t.Fatalf("stale decision count: %v %v", counts, err)
	}
}
