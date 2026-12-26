package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/apps/core/internal/bindings"
	"github.com/bluegardenproject/tracks/apps/core/internal/store"
	"github.com/bluegardenproject/tracks/packages/protocol"
)

func TestStationReview(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "XDG_STATE_HOME", "XDG_CONFIG_HOME", "PATH"} {
		t.Setenv(key, home)
	}
	for name, script := range map[string]string{
		"gh": `test "$GH_TOKEN" = fake-token || exit 2
echo called >> "$HOME/calls"
echo "private output" >&2
exit 1`,
		"op":     `printf fake-token`,
		"claude": `touch "$HOME/unexpected"; exit 1`,
	} {
		if err := os.WriteFile(filepath.Join(home, name), []byte("#!/bin/sh\n"+script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	db, err := store.Open(filepath.Join(home, "core.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	c, err := recoverSessions(home, db)
	if err != nil {
		t.Fatal(err)
	}
	defer c.stopRuns()
	call := func(req protocol.Request, want string) protocol.Reply {
		t.Helper()
		req.Version = protocol.Version
		reply, err := c.call(req)
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Fatalf("%s: got %v, want %q", req.Op, err, want)
		}
		return reply
	}
	dir, err := filepath.Abs("../../../../docs/v4/examples/github")
	if err != nil {
		t.Fatal(err)
	}
	p := call(protocol.Request{Op: "inspect_plugin", Dir: dir}, "").Plugin
	call(protocol.Request{Op: "install_plugin", Dir: dir, Digest: p.Digest}, "")
	inspect := call(protocol.Request{Op: "inspect_plugin", Name: p.Name}, "")
	if len(inspect.Actions) != 1 || inspect.Actions[0].ID != "github/review" {
		t.Fatalf("unsupported action: %+v", inspect.Actions)
	}
	for i := range p.Contributions {
		if p.Contributions[i].ID == "github/reviewer" {
			p.Contributions[i].Permissions = nil
		}
	}
	if a := bindings.Inspect([]protocol.Plugin{*p}, *p); len(a) != 1 || a[0].Problem == "" {
		t.Fatal("accepted a changed provider permission contract")
	}
	st := call(protocol.Request{Op: "create_station", Name: "Research"}, "").StationID
	grant := protocol.Request{Op: "grant_workflow", StationID: st, Name: "github/review", Digest: p.Digest}
	call(grant, "enable")
	enable := protocol.Request{Op: "enable_plugin", StationID: st, Name: p.Name, Digest: p.Digest}
	call(enable, "")
	start := protocol.Request{Op: "start_workflow", Name: grant.Name, StationID: st, Digest: p.Digest,
		Inputs: map[string]string{"pr": "https://github.com/example/repo/pull/7"}}
	call(start, "approval")
	grant.Digest = "old"
	call(grant, "changed")
	grant.Digest, grant.CredentialRef = p.Digest, "raw-value"
	call(grant, "reference")
	grant.CredentialRef = "op://vault/item/field"
	call(grant, "")
	call(grant, "revoke")
	list := func() protocol.Reply {
		t.Helper()
		r := call(protocol.Request{Op: "list"}, "")
		data, _ := json.Marshal(r)
		if strings.Contains(string(data), "op://") || strings.Contains(string(data), "fake-token") {
			t.Fatal("list leaked credential data")
		}
		return r
	}
	approval := func() string {
		t.Helper()
		s, _ := list().Settings.Station(st)
		if len(s.Actions) != 1 || s.Actions[0].Grant == "" {
			t.Fatal("missing approval")
		}
		return s.Actions[0].Grant
	}
	start.Grant = approval()
	start.StationID = "default"
	call(start, "enable")
	start.StationID = st
	bad := start
	bad.Inputs = map[string]string{"pr": "not a PR"}
	call(bad, "URL")
	if len(list().Runs) != 0 {
		t.Fatal("created a run with invalid access or inputs")
	}
	await := func(id, state string) *protocol.Run {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			r := call(protocol.Request{Op: "get_run", ID: id}, "").Run
			if r.State == state && r.Current > 0 {
				return r
			}
			if time.Now().After(deadline) || r.State != "running" {
				t.Fatalf("expected %s, got %+v", state, r)
			}
		}
	}
	failed := await(call(start, "").Run.ID, "failed")
	if !strings.Contains(failed.Report, "gh") || strings.Contains(failed.Report, "private") || failed.Current != 1 ||
		list().Runs[0].Report != "" {
		t.Fatalf("bad failure report: %+v", failed)
	}
	if _, err := os.Stat(filepath.Join(home, "calls")); err != nil {
		t.Fatal("credential did not reach GitHub provider")
	}
	if err := os.WriteFile(filepath.Join(home, "gh"), []byte("#!/bin/sh\nexec /bin/sleep 60\n"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"cancel_run", "revoke_workflow", "disable_plugin", "shutdown"} {
		id := call(start, "").Run.ID
		await(id, "running")
		call(protocol.Request{Op: "forget_run", ID: id}, "finished")
		switch op {
		case "cancel_run":
			call(protocol.Request{Op: op, ID: id}, "")
		case "revoke_workflow":
			call(protocol.Request{Op: op, StationID: st, Name: grant.Name, Grant: start.Grant}, "")
		case "disable_plugin":
			call(protocol.Request{Op: op, StationID: st, Name: enable.Name, Digest: p.Digest}, "")
			call(enable, "")
		case "shutdown":
			c.stopRuns()
			await(id, "interrupted")
			continue
		}
		if op != "cancel_run" {
			call(start, "approval")
			call(grant, "")
			call(start, "approval")
			start.Grant = approval()
		}
		await(id, "cancelled")
	}
	orphan := protocol.Run{ID: "lost", StationID: st, State: "running", Current: 1}
	if err := db.CreateRun(orphan, start.Grant); err != nil {
		t.Fatal(err)
	}
	c, err = recoverSessions(home, db)
	if err != nil {
		t.Fatal(err)
	}
	await(orphan.ID, "interrupted")
	if approval() != start.Grant || await(failed.ID, "failed").Report != failed.Report || len(c.running) != 0 {
		t.Fatal("lost permissions, lost report or replayed a workflow on restart")
	}
	call(protocol.Request{Op: "remove_station", StationID: st}, "empty")
	for _, run := range list().Runs {
		call(protocol.Request{Op: "forget_run", ID: run.ID}, "")
	}
	call(protocol.Request{Op: "remove_station", StationID: st}, "")
}
