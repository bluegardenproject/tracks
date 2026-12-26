package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/apps/core/internal/store"
	"github.com/bluegardenproject/tracks/packages/protocol"
)

const (
	firstPR   = "https://github.com/example/repo/pull/7"
	secondPR  = "https://github.com/example/repo/pull/8"
	firstSHA  = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	secondSHA = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

type board struct {
	t     *testing.T
	home  string
	c     *service
	start protocol.Request
}

func (b *board) call(req protocol.Request, want string) protocol.Reply {
	b.t.Helper()
	req.Version = protocol.Version
	reply, err := b.c.call(req)
	if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
		b.t.Fatalf("%s: got %v, want %q", req.Op, err, want)
	}
	return reply
}

func (b *board) await(id, state string) *protocol.Run {
	b.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		r := b.call(protocol.Request{Op: "get_run", ID: id}, "").Run
		if r.State == state {
			return r
		}
		if time.Now().After(deadline) || r.State != "running" {
			b.t.Fatalf("expected %s, got %+v", state, r)
		}
	}
}

func (b *board) write(name, data string) {
	b.t.Helper()
	if err := os.WriteFile(filepath.Join(b.home, name), []byte(data), 0700); err != nil {
		b.t.Fatal(err)
	}
}

func (b *board) restart() {
	b.t.Helper()
	if b.c != nil {
		b.c.stopRuns()
		b.c.db.Close()
	}
	db, err := store.Open(filepath.Join(b.home, "core.db"))
	if err != nil {
		b.t.Fatal(err)
	}
	b.c, err = recoverSessions(b.home, db)
	if err != nil {
		db.Close()
		b.t.Fatal(err)
	}
}

func newBoard(t *testing.T, action string) *board {
	t.Helper()
	b := &board{t: t, home: t.TempDir()}
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "PATH"} {
		t.Setenv(key, b.home)
	}
	for _, key := range []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL", "CLAUDE_CODE_OAUTH_TOKEN"} {
		t.Setenv(key, "")
	}
	b.write("gh", `#!/bin/sh
set -eu
n=${3##*/}
case "$n" in
  7) rev=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa; other=8 ;;
  8) rev=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb; other=7 ;;
  *) exit 2 ;;
esac
echo "$2" >> "$HOME/calls-$n"
if test -f "$HOME/barrier"; then
  while ! test -f "$HOME/calls-$other"; do /bin/sleep 0.01; done
fi
if test -f "$HOME/denied"; then echo 'HTTP 401' >&2; exit 1; fi
if test -f "$HOME/transient" && ! test -f "$HOME/retried"; then
  echo once > "$HOME/retried"
  echo 'HTTP 503 private' >&2
  exit 1
fi
case "$2" in
  view) printf '{"headRefOid":"%s","changedFiles":1,"url":"%s"}' "$rev" "$3" ;;
  diff) printf 'diff --git a/a b/a\n+private-diff-%s\n' "$n" ;;
  *) exit 3 ;;
esac
`)
	b.write("claude", `#!/bin/sh
input=$(/bin/cat)
echo called >> "$HOME/reviews"
case "$input" in
  *private-diff-7*) echo "First finding" ;;
  *private-diff-8*) echo "Second finding" ;;
  *) exit 1 ;;
esac
`)
	b.restart()
	t.Cleanup(func() {
		if b.c != nil {
			b.c.stopRuns()
			b.c.db.Close()
		}
	})
	st := b.call(protocol.Request{Op: "create_station", Name: "Board"}, "").StationID
	for _, name := range []string{"github", "review-board"} {
		dir, err := filepath.Abs("../../../../docs/v4/examples/" + name)
		if err != nil {
			t.Fatal(err)
		}
		p := b.call(protocol.Request{Op: "inspect_plugin", Dir: dir}, "").Plugin
		b.call(protocol.Request{Op: "install_plugin", Dir: dir, Digest: p.Digest}, "")
		b.call(protocol.Request{Op: "enable_plugin", Name: p.Name, StationID: st, Digest: p.Digest}, "")
		if name == "review-board" {
			b.start = protocol.Request{Op: "grant_workflow", Name: name + "/" + action, StationID: st, Digest: p.Digest}
			b.call(b.start, "")
		}
	}
	s, _ := b.call(protocol.Request{Op: "list"}, "").Settings.Station(st)
	if len(s.Actions) != 1 || len(s.Actions[0].Inputs) != 2 || len(s.Actions[0].Preview) < 3 {
		t.Fatalf("missing approved action details: %+v", s)
	}
	b.start.Op, b.start.Grant = "start_workflow", s.Actions[0].Grant
	b.start.Inputs = map[string]string{"first": firstPR, "second": secondPR}
	return b
}

func TestParallelBoard(t *testing.T) {
	b := newBoard(t, "pair")
	b.write("barrier", "")
	b.start.Inputs["second"] = "https://example.org"
	b.call(b.start, "URL")
	if len(b.call(protocol.Request{Op: "list"}, "").Runs) != 0 {
		t.Fatal("started before all URLs passed validation")
	}
	b.start.Inputs["second"] = secondPR
	id := b.call(b.start, "").Run.ID
	r := b.await(id, "waiting")
	if len(r.Progress) != 6 || r.Current != 6 || len(r.Results) != 0 || len(r.Evidence) != 2 ||
		r.Evidence["left/inspect"] != "First finding" || r.Evidence["right/inspect"] != "Second finding" {
		t.Fatalf("incomplete evidence: %+v", r)
	}
	for _, s := range r.Progress {
		url, rev := firstPR, firstSHA
		if strings.Contains(s.ID, "right") {
			url, rev = secondPR, secondSHA
		}
		if s.Subject != url || s.Revision != rev || len(s.Attempts) != 1 {
			t.Fatalf("incorrect provenance: %+v", s)
		}
	}
	summary, _ := json.Marshal(b.call(protocol.Request{Op: "list"}, ""))
	detail, _ := json.Marshal(r)
	if strings.Contains(string(summary), "First finding") || strings.Contains(string(summary), "Second finding") || strings.Contains(string(detail), "private-diff") {
		t.Fatal("leaked report in list or raw diff in detail")
	}
	b.call(protocol.Request{Op: "forget_run", ID: id}, "finished")
	decision := protocol.Request{Op: "decide_run", ID: id, Step: "accept-left", Revision: secondSHA, Decision: "approve"}
	b.call(decision, "stale")
	decision.Revision = firstSHA
	b.call(decision, "")
	b.call(decision, "stale")
	b.restart()
	r = b.await(id, "waiting")
	if r.Progress[4].State != "approved" || r.Progress[4].Attempts[0].State != "approved" || r.Evidence["right/inspect"] != "Second finding" {
		t.Fatalf("lost decision or evidence on restart: %+v", r)
	}
	decision.Step, decision.Revision = "accept-right", secondSHA
	b.call(decision, "")
	r = b.await(id, "completed")
	if r.Results["first-accepted"] != "true" || r.Results["second-accepted"] != "true" {
		t.Fatalf("missing results: %+v", r)
	}
	calls, err := os.ReadFile(filepath.Join(b.home, "reviews"))
	if err != nil || string(calls) != "called\ncalled\n" {
		t.Fatalf("replayed reviews: %s, %v", calls, err)
	}
	b.call(decision, "not waiting")
	b.call(protocol.Request{Op: "forget_run", ID: id}, "")
	b.call(protocol.Request{Op: "get_run", ID: id}, "no longer")
}

func TestWaitingRunStops(t *testing.T) {
	for _, op := range []string{"cancel_run", "revoke_workflow", "disable_plugin", "decide_run"} {
		t.Run(op, func(t *testing.T) {
			b := newBoard(t, "pair")
			id := b.call(b.start, "").Run.ID
			b.await(id, "waiting")
			req := protocol.Request{Op: op, ID: id, StationID: b.start.StationID, Name: b.start.Name, Grant: b.start.Grant}
			want := "cancelled"
			switch op {
			case "disable_plugin":
				req.Name, req.Digest = "review-board", b.start.Digest
			case "decide_run":
				req.Decision, req.Step, req.Revision = "reject", "accept-left", firstSHA
				want = "rejected"
			}
			b.call(req, "")
			r := b.await(id, want)
			if len(r.Results) != 0 || r.Progress[4].State != want || r.Progress[5].State != "cancelled" || r.Progress[5].Attempts[0].State != "cancelled" {
				t.Fatalf("stale decisions: %+v", r)
			}
			b.call(protocol.Request{Op: "decide_run", ID: id, Step: "accept-right", Revision: secondSHA, Decision: "approve"}, "not waiting")
		})
	}
}

func TestOptionalReviewAndRetry(t *testing.T) {
	b := newBoard(t, "second-opinion")
	b.start.Inputs = map[string]string{"pr": firstPR, "twice": "false"}
	b.write("transient", "")
	r := b.await(b.call(b.start, "").Run.ID, "completed")
	a := r.Progress[0].Attempts
	if len(a) != 2 || a[0].State != "failed" || strings.Contains(a[0].Error, "private") || a[1].State != "done" ||
		r.Progress[2].State != "skipped" || len(r.Progress[2].Attempts) != 0 || len(r.Evidence) != 1 || r.Results["report"] != "First finding" {
		t.Fatalf("unexpected retry or skip: %+v", r)
	}
	b.start.Inputs["twice"] = "true"
	r = b.await(b.call(b.start, "").Run.ID, "completed")
	if len(r.Evidence) != 2 || r.Progress[2].Revision != firstSHA {
		t.Fatalf("missing second opinion: %+v", r)
	}
	b.write("claude", "#!/bin/sh\necho 'HTTP 503' >&2\nexit 1\n")
	r = b.await(b.call(b.start, "").Run.ID, "failed")
	if len(r.Progress[1].Attempts) > 1 || len(r.Progress[2].Attempts) > 1 || len(r.Results) != 0 {
		t.Fatalf("model retry or false success: %+v", r)
	}
	b.write("denied", "")
	r = b.await(b.call(b.start, "").Run.ID, "failed")
	if len(r.Progress[0].Attempts) != 1 || r.Progress[1].State != "cancelled" {
		t.Fatalf("retried denied read: %+v", r)
	}
}

func TestCancelDuringReadBackoff(t *testing.T) {
	b := newBoard(t, "second-opinion")
	b.start.Inputs = map[string]string{"pr": firstPR, "twice": "false"}
	b.write("transient", "")
	id := b.call(b.start, "").Run.ID
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		r := b.await(id, "running")
		if r.Progress[0].State == "retrying" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no backoff: %+v", r)
		}
	}
	b.call(protocol.Request{Op: "cancel_run", ID: id}, "")
	r := b.await(id, "cancelled")
	if r.Progress[0].State != "cancelled" || len(r.Progress[0].Attempts) != 1 || r.Progress[0].Attempts[0].State != "failed" {
		t.Fatalf("lost failed attempt or started another read: %+v", r.Progress)
	}
}

func TestInterruptIncompleteBoard(t *testing.T) {
	b := newBoard(t, "pair")
	r := protocol.Run{ID: "lost", StationID: b.start.StationID, State: "running", Progress: []protocol.RunStep{
		{ID: "left/inspect", State: "done"},
		{ID: "accept-left", State: "waiting", Attempts: []protocol.Attempt{{State: "waiting"}}},
		{ID: "right/fetch", State: "retrying", Attempts: []protocol.Attempt{{State: "failed"}}},
		{ID: "right/inspect", State: "pending"},
	}}
	if err := b.c.db.CreateRun(r, b.start.Grant); err != nil {
		t.Fatal(err)
	}
	b.restart()
	got := b.await(r.ID, "interrupted")
	if got.Progress[0].State != "done" || got.Progress[1].Attempts[0].State != "interrupted" ||
		got.Progress[2].State != "interrupted" || got.Progress[2].Attempts[0].State != "failed" || got.Progress[3].State != "interrupted" {
		t.Fatalf("wrong interrupted steps: %+v", got.Progress)
	}
}
