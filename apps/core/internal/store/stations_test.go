package store

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

func TestUpgradeSessionRegistry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "core.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(schema + tracks + `
		INSERT INTO sessions VALUES ('a', 23), ('b', NULL);
		INSERT INTO tracks VALUES ('work','b','task','cursor','/work','/repo','branch','base');`); err != nil {
		t.Fatal(err)
	}
	old.Close()
	for range 2 {
		r, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		records, err := r.Load()
		if err != nil || len(records) != 2 {
			t.Fatalf("upgrade: %+v, %v", records, err)
		}
		shell, track := records[0], records[1]
		if shell.StationID != protocol.DefaultStation || shell.ExitCode == nil || *shell.ExitCode != 23 ||
			track.StationID != protocol.DefaultStation || track.ExitCode != nil || track.Track == nil ||
			track.Track.Engine != "cursor" || track.Track.ID != "work" || track.Track.Repo != "/repo" {
			t.Fatalf("changed existing work: %+v %+v", records, track.Track)
		}
		if err := r.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestStationLifecycle(t *testing.T) {
	r, err := Open(filepath.Join(t.TempDir(), "core.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(r.CreateStation("a", "Alpha"))
	if r.CreateStation("b", "alpha") == nil || r.RemoveStation(protocol.DefaultStation) == nil {
		t.Fatal("allowed duplicate name or default removal")
	}
	must(r.RegisterRepository("a", "/repo"))
	must(r.RegisterRepository(protocol.DefaultStation, "/repo"))
	must(r.RegisterRepository("a", "/repo"))
	must(r.RenameStation("a", "Beta"))
	must(r.SetAgent("", protocol.Agent{Engine: "cursor", Model: "global"}))
	must(r.SetAgent("a", protocol.Agent{Engine: "claude", Model: "local"}))
	settings, err := r.Settings()
	must(err)
	a, ok := settings.Station("a")
	d, _ := settings.Station("")
	if !ok || a.Name != "Beta" || len(settings.Repositories) != 1 || len(a.Repositories) != 1 || len(d.Repositories) != 1 ||
		a.Inherited || a.Agent.Model != "local" || !d.Inherited || d.Agent.Model != "global" {
		t.Fatalf("settings: %+v", settings)
	}
	must(r.Add("live", "a", nil))
	if r.RemoveStation("a") == nil || r.Add("orphan", "missing", nil) == nil {
		t.Fatal("lost session owner")
	}
	must(r.Remove("live"))
	must(r.RemoveStation("a"))
	if r.ForgetRepository("/repo") == nil {
		t.Fatal("removed a shared repository")
	}
	must(r.UnassignRepository(protocol.DefaultStation, "/repo"))
	must(r.ForgetRepository("/repo"))
}
