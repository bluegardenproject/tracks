package store

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

func TestTeamRecoveryAndOwnership(t *testing.T) {
	path := filepath.Join(t.TempDir(), "core.db")
	r, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"one", "two"} {
		if err := r.AddParticipant(protocol.Session{ID: id, StationID: "default"}, id+"-secret", nil); err != nil {
			t.Fatal(err)
		}
	}
	ledger := &protocol.Team{Main: "one", Limit: 3, Budget: 8}
	if err := r.EnableTeam(ledger); err != nil {
		t.Fatal(err)
	}
	ledger.Messages = []protocol.RelayEvent{{Number: 1, Kind: "decision", From: "main", To: "user", Text: "Proceed?", Options: []string{"yes", "no"}}}
	if err := r.SaveTeam(ledger, 1); err != nil {
		t.Fatal(err)
	}
	ledger.Assignments = []protocol.Assignment{{Brief: protocol.Brief{ID: "research", Role: "train"}, Session: "child", State: "running"}}
	child := protocol.Session{ID: "child", StationID: "default", Main: "one", Assignment: "research"}
	if err := r.AddParticipant(child, "child-secret", ledger); err != nil {
		t.Fatal(err)
	}
	if err := r.Remove("one"); err == nil {
		t.Fatal("removed parent of active participant")
	}
	duplicate := child
	duplicate.ID = "orphan"
	if err := r.AddParticipant(duplicate, "another-secret", ledger); err == nil {
		t.Fatal("second child for one assignment")
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	r, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if found, err := r.Team("one"); err != nil || !reflect.DeepEqual(found, ledger) {
		t.Fatalf("restored ledger: %+v, %v", found, err)
	}
	if counts, err := r.DecisionCounts(); err != nil || counts["one"] != 1 || len(counts) != 1 {
		t.Fatalf("decision counts: %v %v", counts, err)
	}
	if sessions, err := r.Load(); err != nil || len(sessions) != 3 || !reflect.DeepEqual(sessions[0], child) {
		t.Fatalf("child link or rollback: %+v %v", sessions, err)
	}
	for _, tc := range []struct{ key, id, who string }{
		{"one-secret", "one", "main"}, {"child-secret", "child", "research"},
	} {
		if id, who, err := r.Participant("one", tc.key); err != nil || id != tc.id || who != tc.who {
			t.Fatalf("identity: %q %q %v", id, who, err)
		}
		if _, _, err := r.Participant("two", tc.key); err == nil {
			t.Fatal("key crossed between teams")
		}
	}
	if err := r.Remove("child"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.Participant("one", "child-secret"); err == nil {
		t.Fatal("retired child still active")
	}
	if err := r.Remove("one"); err != nil {
		t.Fatal(err)
	}
	if found, err := r.Team("one"); err != nil || found != nil {
		t.Fatalf("ledger survived Main: %+v %v", found, err)
	}
}
