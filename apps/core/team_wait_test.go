package main

import (
	"context"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

func fingerprintOf(t *testing.T, version int) string {
	t.Helper()
	_, fp, err := teamClient{key: testKey}.render(team(version))
	if err != nil {
		t.Fatal(err)
	}
	return fp
}

func TestWaitPrintsTheChangedSnapshot(t *testing.T) {
	shortTimeouts(t)
	var served atomic.Int32
	m := startCore(t, func(_ int, _ protocol.Request, c net.Conn) {
		version := 1
		if served.Add(1) > 3 {
			version = 2
		}
		replyWith(protocol.Reply{Team: team(version)})(0, protocol.Request{}, c)
	})
	res := execTeam(t, context.Background(), neverRead{t}, "wait", "--timeout", "5s")
	if res.failure != nil || res.exit != 0 {
		t.Fatalf("exit %d: %q", res.exit, res.err)
	}
	if !strings.Contains(res.out, `"version":2`) || !strings.Contains(res.err, "changed; fingerprint "+fingerprintOf(t, 2)) {
		t.Fatalf("out %q err %q", res.out, res.err)
	}
	for _, op := range m.ops() {
		if op != "team_get" {
			t.Fatalf("wait made a %s call", op)
		}
	}
	if len(m.ops()) != 4 {
		t.Fatalf("ops = %v", m.ops())
	}
}

func TestWaitSinceReturnsAtOnceWhenAlreadyChanged(t *testing.T) {
	shortTimeouts(t)
	m := startCore(t, replyWith(protocol.Reply{Team: team(5)}))
	res := execTeam(t, context.Background(), neverRead{t}, "wait", "--since", fingerprintOf(t, 4))
	if res.failure != nil || res.exit != 0 || !strings.Contains(res.out, `"version":5`) || len(m.ops()) != 1 {
		t.Fatalf("exit %d out %q err %q ops %v", res.exit, res.out, res.err, m.ops())
	}
}

func TestWaitSeesStateThatIsNotAMessage(t *testing.T) {
	shortTimeouts(t)
	var served atomic.Int32
	startCore(t, func(_ int, _ protocol.Request, c net.Conn) {
		tm := team(1)
		tm.Assignments = []protocol.Assignment{{Brief: protocol.Brief{ID: "api"}, State: "running"}}
		if served.Add(1) > 2 {
			tm.Assignments[0].State = "reported"
			tm.Assignments[0].Revision = "abc"
		}
		replyWith(protocol.Reply{Team: tm})(0, protocol.Request{}, c)
	})
	res := execTeam(t, context.Background(), neverRead{t}, "wait", "--timeout", "5s")
	if res.failure != nil || !strings.Contains(res.out, `"reported"`) {
		t.Fatalf("out %q err %q", res.out, res.err)
	}
}

func TestWaitTimesOutWithStatusTwo(t *testing.T) {
	shortTimeouts(t)
	startCore(t, replyWith(protocol.Reply{Team: team(1)}))
	start := time.Now()
	res := execTeam(t, context.Background(), neverRead{t}, "wait", "--timeout", "1s")
	if res.failure != nil || res.exit != 2 || res.out != "" {
		t.Fatalf("exit %d out %q err %q", res.exit, res.out, res.err)
	}
	if !strings.Contains(res.err, "no change within 1s; fingerprint "+fingerprintOf(t, 1)) {
		t.Fatalf("err = %q", res.err)
	}
	if d := time.Since(start); d < time.Second || d > 3*time.Second {
		t.Fatalf("waited %s", d)
	}
}

func TestWaitFailsFastOnCoreErrors(t *testing.T) {
	shortTimeouts(t)
	m := startCore(t, replyWith(protocol.Reply{Error: "unknown team key"}))
	res := execTeam(t, context.Background(), neverRead{t}, "wait", "--timeout", "5s")
	if res.failure == nil || !strings.Contains(res.err, "unknown team key") || len(m.ops()) != 1 {
		t.Fatalf("err %q ops %v", res.err, m.ops())
	}
}

func TestWaitRidesOutACoreRestart(t *testing.T) {
	shortTimeouts(t)
	var served atomic.Int32
	m := startCore(t, func(_ int, _ protocol.Request, c net.Conn) {
		switch served.Add(1) {
		case 1:
			replyWith(protocol.Reply{Team: team(1)})(0, protocol.Request{}, c)
		case 2, 3:
		default:
			replyWith(protocol.Reply{Team: team(2)})(0, protocol.Request{}, c)
		}
	})
	res := execTeam(t, context.Background(), neverRead{t}, "wait", "--timeout", "10s")
	if res.failure != nil || !strings.Contains(res.out, `"version":2`) {
		t.Fatalf("out %q err %q", res.out, res.err)
	}
	if len(m.ops()) < 4 {
		t.Fatalf("ops = %v", m.ops())
	}
}

func TestWaitReportsAConnectionThatStaysDown(t *testing.T) {
	shortTimeouts(t)
	m := startCore(t, func(_ int, _ protocol.Request, c net.Conn) { c.Close() })
	res := execTeam(t, context.Background(), neverRead{t}, "wait", "--timeout", "1s")
	if res.failure == nil || res.exit != 0 || !strings.Contains(res.err, "team_get") {
		t.Fatalf("exit %d err %q", res.exit, res.err)
	}
	if len(m.ops()) < 2 {
		t.Fatal("did not keep trying")
	}
}

func TestWaitStopsOnSignal(t *testing.T) {
	shortTimeouts(t)
	startCore(t, replyWith(protocol.Reply{Team: team(1)}))
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	start := time.Now()
	res := execTeam(t, ctx, neverRead{t}, "wait", "--timeout", "30s")
	if res.failure == nil || !strings.Contains(res.err, "interrupted") || time.Since(start) > 3*time.Second {
		t.Fatalf("err %q after %s", res.err, time.Since(start))
	}
}

func TestWaitFlagsAreChecked(t *testing.T) {
	m := startCore(t, replyWith(protocol.Reply{Team: team(1)}))
	for _, args := range [][]string{
		{"wait", "--since", "nope"},
		{"wait", "--since", strings.ToUpper(fingerprintOf(t, 1))},
		{"wait", "--timeout", "0s"},
		{"wait", "--timeout", "3m"},
		{"wait", "7"},
		{"wait", "--key", "x"},
	} {
		if res := execTeam(t, context.Background(), neverRead{t}, args...); res.failure == nil {
			t.Errorf("%v accepted", args)
		}
	}
	if m.conns.Load() != 0 {
		t.Fatal("contacted Core")
	}
}
