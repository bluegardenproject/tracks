package apps_test

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

// Drive the installed agent CLI from inside each supervised PTY. Only the
// provider is a fixture; it never receives a key from the test harness.
const teamAgent = `#!/bin/sh
set -eu
stty -echo
name=${TRACKS_ASSIGNMENT-main}
test -n "$TRACKS_TEAM_KEY"
test -n "$TRACKS_TEAM_MAIN"
test -z "${TRACKS_ID-}"
if [ "$name" != main ]; then
  test "$1" = --model && test "$2" = preview-model || exit 23
  printf '%s' "$3" > "$HOME/$name.brief"
fi
echo "$name $$" >> "$HOME/starts"
if [ "$name" = silent ]; then exit 0; fi
echo "Ready: $name"
while read -r n op body; do
  if printf '%s\n' "$body" | "$TRACKS_CORE" team "$op" > "$HOME/$n.tmp" 2>&1; then
    mv "$HOME/$n.tmp" "$HOME/$n.ok"
  else
    mv "$HOME/$n.tmp" "$HOME/$n.error"
  fi
done
`

func exerciseTeam(t *testing.T, home, repo, socket string, send func(string), wait func(string) string, restart func(func())) {
	write(t, home+"/bin/claude", teamAgent)
	call := func(op, id string, cmd *protocol.TeamCommand) protocol.Reply {
		t.Helper()
		var r protocol.Reply
		req := protocol.Request{Op: op, Version: protocol.Version, ID: id, Team: cmd}
		if op == "create_track" {
			req.Dir, req.Name, req.Model = repo, "Coordination", "preview-model"
		}
		if err := exchange(socket, req, &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	created := call("create_track", "", nil)
	if created.Error != "" || created.Session == nil {
		t.Fatalf("Main: %+v", created)
	}
	main := created.Session.ID
	root := created.Session.Track.Dir
	wait("Coordination")
	send("\r")
	wait("Ready: main")
	sequence := 0
	run := func(id, op, body string, success bool) *protocol.Team {
		t.Helper()
		sequence++
		n := fmt.Sprint(sequence)
		var r protocol.Reply
		req := protocol.Request{Version: protocol.Version, Op: "input", ID: id, Text: n + " " + op + " " + body + "\r"}
		if err := exchange(socket, req, &r); err != nil || r.Error != "" {
			t.Fatalf("%s input: %v %s", op, err, r.Error)
		}
		for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(15 * time.Millisecond) {
			for _, suffix := range []string{".ok", ".error"} {
				data, err := os.ReadFile(home + "/" + n + suffix)
				if err != nil {
					continue
				}
				if (suffix == ".ok") != success {
					t.Fatalf("%s %s: unexpected %s: %s", op, body, suffix, data)
				}
				if !success {
					return nil
				}
				var result *protocol.Team
				if err := json.Unmarshal(data, &result); err != nil {
					t.Fatalf("%s output %s: %v", op, data, err)
				}
				return result
			}
		}
		t.Fatalf("%s: agent did not respond, sessions: %+v", op, call("list", "", nil).Sessions)
		return nil
	}
	plan := `{"version":0,"reason":"split","briefs":[{"id":"build","role":"side","objective":"implement","criteria":"tests"},{"id":"audit","role":"train","objective":"inspect","criteria":"findings"},{"id":"qa","role":"train","objective":"check","criteria":"verify","needs":["build"]}]}`
	if run(main, "get", "", true) != nil {
		t.Fatal("delegation should be opt-in")
	}
	run(main, "plan", plan, false)
	send("\x02p")
	wait("Enable delegation")
	send("e")
	wait("may incur charges")
	send("\x1b[B\r")
	wait("Participants")
	send("\x1b")
	wait("Ready: main")
	write(t, root+"/source", "new base")
	git(t, root, "commit", "-qam", "Main base")
	base := git(t, root, "rev-parse", "HEAD")
	ledger := run(main, "plan", plan, true)
	if ledger.Version != 1 || len(ledger.Assignments) != 3 || ledger.Assignments[2].State != "queued" {
		t.Fatalf("plan: %+v", ledger)
	}
	build, audit := ledger.Assignments[0], ledger.Assignments[1]
	var sideDir string
	for _, s := range call("list", "", nil).Sessions {
		if s.ID == main {
			continue
		}
		if s.Main != main || (s.ID == audit.Session) != (s.Track == nil) {
			t.Fatalf("participant identity: %+v", s)
		}
		if s.ID == build.Session {
			sideDir = s.Track.Dir
		}
	}
	if sideDir == "" || sideDir == root || read(t, sideDir+"/source") != "new base" || audit.Base != base || build.Base != base {
		t.Fatalf("incorrect fan-out: %+v", ledger)
	}
	run(audit.Session, "plan", plan, false)
	run(audit.Session, "send", `{"to":"build","kind":"question","text":"Which fixture?"}`, true)
	run(build.Session, "send", `{"to":"audit","kind":"answer","reply_to":1,"text":"local"}`, true)
	run(main, "plan", plan, false)
	revised := run(main, "plan", `{"version":1,"reason":"use findings","briefs":[{"id":"qa","role":"train","objective":"inspect both","criteria":"summary","needs":["build","audit"]}]}`, true)
	if revised.Version != 2 || len(revised.History) != 2 || revised.Assignments[0].Session != build.Session || revised.Assignments[1].Session != audit.Session {
		t.Fatalf("replan restarted work: %+v", revised)
	}
	send("\x02d")
	wait("Grand Central · 1")
	send("\r")
	wait("Ready: main")
	send("\x02p")
	wait("audit")
	send("3")
	wait("use findings")
	send("1jj\r")
	wait("Participants › audit")
	wait("End…")
	send("o")
	wait("Ready: audit")
	send("\x02p")
	wait("Participants")
	send("o")
	wait("Ready: main")
	for _, req := range []struct{ op, id string }{{"end_track", main}, {"stop", audit.Session}, {"stop", build.Session}} {
		if call(req.op, req.id, nil).Error == "" {
			t.Fatal("bypassed team cleanup")
		}
	}
	write(t, sideDir+"/source", "feature")
	run(build.Session, "report", `{"text":"dirty"}`, false)
	git(t, sideDir, "commit", "-qam", "feature")
	rev := git(t, sideDir, "rev-parse", "HEAD")
	run(build.Session, "report", `{"text":"tests passed"}`, true)
	run(audit.Session, "report", `{"text":"verified fixture"}`, true)
	run(main, "send", `{"kind":"decision","to":"user","text":"Continue to QA?","options":["Proceed","Hold"]}`, true)
	accept := `{"assignment":"build","revision":"` + rev + `"}`
	run(main, "accept", accept, false)
	if r := call("list", "", nil); len(r.Sessions) != 3 {
		t.Fatalf("unexpected number of agents: %+v", r)
	}
	starts := read(t, home+"/starts")
	restart(nil)
	restored := run(main, "get", "", true)
	if len(restored.Messages) != 3 || restored.Messages[1].From != "build" || restored.Messages[2].Kind != "decision" || read(t, home+"/starts") != starts {
		t.Fatalf("lost relay or replayed work: %+v", restored)
	}
	wait("Ready: main")
	send("\x02p")
	wait("Participants")
	send("2")
	wait("Continue to QA?")
	send("a")
	wait("Answer #3")
	send("\x1b[B\r")
	wait("No decisions are waiting")
	send("\x1b")
	wait("Ready: main")
	if call("team_answer", main, &protocol.TeamCommand{ReplyTo: 3, Text: "Hold"}).Error == "" {
		t.Fatal("accepted a duplicate decision")
	}
	run(main, "accept", `{"assignment":"build","revision":"`+base+`"}`, false)
	write(t, sideDir+"/ignored", "preserve")
	run(main, "accept", accept, false)
	if err := os.Remove(sideDir + "/ignored"); err != nil {
		t.Fatal(err)
	}
	result := run(main, "accept", accept, true)
	if result.Assignments[2].Session != "" || result.Messages[3].From != "user" || result.Messages[3].Text != "Proceed" {
		t.Fatalf("unexpected decision or early fan-in: %+v", result)
	}
	result = run(main, "accept", `{"assignment":"audit","revision":"`+base+`"}`, true)
	qa := result.Assignments[2]
	if qa.Session == "" || qa.State != "running" {
		t.Fatalf("no fan-in: %+v", result)
	}
	run(qa.Session, "get", "", true)
	if brief := read(t, home+"/qa.brief"); !strings.Contains(brief, "verified fixture") || !strings.Contains(brief, rev) || !strings.Contains(brief, "inspect both") {
		t.Fatalf("missing evidence in brief: %s", brief)
	}
	if r := call("team_cancel", main, &protocol.TeamCommand{Assignment: "qa"}); r.Error != "" || r.Team.Assignments[2].Session != qa.Session {
		t.Fatalf("cancel should keep session: %+v", r)
	}
	run(qa.Session, "report", `{"text":"late"}`, false)
	result = run(main, "plan", `{"version":2,"reason":"check remaining work","briefs":[{"id":"silent","role":"train","objective":"inspect","criteria":"report"}]}`, true)
	if last := result.Assignments[3]; last.Session != "" || last.State != "queued" {
		t.Fatal("cancel or acceptance freed a slot while a child was still open")
	}
	file := home + "/state/tracks-v4/trains/" + qa.Session + "/work"
	write(t, file, "unsaved")
	run(main, "release", `{"assignment":"qa"}`, false)
	if read(t, file) != "unsaved" {
		t.Fatal("lost Train files")
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	result = run(main, "release", `{"assignment":"qa"}`, true)
	if result.Assignments[3].Session == "" {
		t.Fatal("release did not dispatch the next eligible assignment")
	}
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		r := call("team_get", main, nil)
		if r.Error != "" {
			t.Fatal(r.Error)
		}
		if r.Team.Assignments[3].State == "failed" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("silent exit did not fail: %+v", r.Team)
		}
	}
	for _, id := range []string{"silent", "audit", "build"} {
		run(main, "release", `{"assignment":"`+id+`"}`, true)
	}
	if r := call("end_track", main, nil); r.Error != "" {
		t.Fatal(r.Error)
	}
	if files, err := os.ReadDir(home + "/state/tracks-v4/assignments"); err != nil || len(files) > 0 {
		t.Fatalf("retired briefs: %v %v", files, err)
	}
	if len(call("list", "", nil).Sessions) != 0 || git(t, repo, "show", build.Branch+":source") != "feature" || read(t, repo+"/source") != "local edits" || len(strings.Split(read(t, home+"/starts"), "\n")) != 5 {
		t.Fatal("unexpected launch, session leak or lost work")
	}
}
