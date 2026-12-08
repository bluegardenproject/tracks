package cli

import (
	"errors"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/rpc"
	"github.com/bluegardenproject/tracks/internal/track"
)

func TestPlatformSides(t *testing.T) {
	sides, err := platformSides(rpc.SideListResult{Sides: []rpc.SideTrack{
		{ID: "a", Name: "relay-store", Status: "active", StatusID: "active", PRID: "none"},
		{ID: "b", Name: "relay-cli", Title: "Relay CLI", Status: "done", StatusID: "done", PR: "2 PRs open", PRID: "open"},
		{ID: "c", Name: "later", Status: "?", StatusID: "new-status", PR: "PR queued", PRID: "queued"},
	}}, nil)
	if err != nil || len(sides) != 3 {
		t.Fatalf("platformSides = %+v, %v", sides, err)
	}
	if s := sides[0]; s.ID != "a" || s.Status != track.Active || s.PR.Label != "" {
		t.Errorf("relay-store = %+v; want active, no PR badge", s)
	}
	if s := sides[1]; s.Name != "Relay CLI" || s.Status != track.Done || s.PR.Badge != track.PRsOpen.Badge || s.PR.Label != "2 PRs open" {
		t.Errorf("relay-cli = %+v; want its title, done, the PR badge with the daemon's label", s)
	}
	if s := sides[2]; s.Status.Label != "" || s.PR.Label != "" {
		t.Errorf("a newer daemon's statuses = %+v; want no badges for what this one doesn't know", s)
	}
	if _, err := platformSides(rpc.SideListResult{}, errors.New("no daemon")); err == nil {
		t.Error("the daemon's error is dropped")
	}
	main, err := platformSides(rpc.SideListResult{Main: &rpc.SideTrack{ID: "m", Name: "api-cache", Title: "API cache"}}, nil)
	if err != nil || len(main) != 1 || !main[0].Main || main[0].ID != "m" || main[0].Name != "API cache" {
		t.Errorf("a side track's main track = %+v, %v; want it marked Main, under its title", main, err)
	}
}

func TestPlatformSidesHidesEnded(t *testing.T) {
	sides, err := platformSides(rpc.SideListResult{Sides: []rpc.SideTrack{
		{ID: "a", Name: "relay-store", StatusID: "active"},
		{ID: "b", Name: "relay-cli", StatusID: "done", Ended: true},
		{ID: "c", Name: "relay-docs", StatusID: "exited"},
		{ID: "d", Name: "relay-ui", StatusID: "closed", Ended: true},
	}}, nil)
	if err != nil || len(sides) != 2 || sides[0].ID != "a" || sides[1].ID != "c" {
		t.Errorf("platformSides = %+v, %v; want relay-store and relay-docs, the open ones, in order", sides, err)
	}
	none, err := platformSides(rpc.SideListResult{Sides: []rpc.SideTrack{{ID: "b", Name: "relay-cli", Ended: true}}}, nil)
	if err != nil || len(none) != 0 {
		t.Errorf("every side track ended = %+v, %v; want none, the Platform's empty state", none, err)
	}
}

func TestPlatformEntriesListsEveryTrain(t *testing.T) {
	entries, err := platformEntries([]rpc.Train{
		{Handle: "reviewer-1", StatusID: "done", OutcomeID: "pass"},
		{Handle: "reviewer-2", StatusID: "active"},
		{Handle: "reviewer-3", StatusID: "exited", Held: true},
		{Handle: "reviewer-4", StatusID: "error"},
		{Handle: "reviewer-5", StatusID: "action_required"},
	}, nil)
	var got []string
	for _, e := range entries {
		got = append(got, e.Handle)
	}
	if err != nil || strings.Join(got, " ") != "reviewer-1 reviewer-2 reviewer-3 reviewer-4 reviewer-5" {
		t.Fatalf("platformEntries = %v, %v; want every train in order", got, err)
	}
	if e := entries[0]; e.Status != track.Done || e.Outcome.ID != "pass" {
		t.Errorf("a reported reviewer = %+v; want done with its outcome badge", e)
	}
	if e := entries[2]; e.Status != track.Exited || !e.Held {
		t.Errorf("a held train = %+v; want its status and Held", e)
	}
	if _, err := platformEntries(nil, errors.New("no daemon")); err == nil {
		t.Error("the daemon's error is dropped")
	}
}

func TestPlatformEntriesCarryTheLabel(t *testing.T) {
	entries, err := platformEntries([]rpc.Train{
		{Handle: "daily-errors", Label: "[Acme Logs] daily errors", StatusID: "active"},
		{Handle: "reviewer-1", StatusID: "active"},
	}, nil)
	if err != nil || len(entries) != 2 || entries[0].Handle != "daily-errors" || entries[0].Label != "[Acme Logs] daily errors" || entries[1].Label != "" {
		t.Errorf("platformEntries = %+v, %v", entries, err)
	}
}
