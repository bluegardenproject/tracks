package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/packages/protocol"
	"github.com/spf13/cobra"
)

const (
	testMain = "main0123456789abcdef"
	testKey  = "k3y-SECRET-0123456789"
)

// mockCore answers on the socket the CLI resolves from XDG_STATE_HOME.
type mockCore struct {
	mu       sync.Mutex
	requests []protocol.Request
	raw      [][]byte
	conns    atomic.Int32
	handle   func(n int, req protocol.Request, conn net.Conn)
}

func replyWith(reply protocol.Reply) func(int, protocol.Request, net.Conn) {
	return func(_ int, _ protocol.Request, conn net.Conn) {
		reply.Version = protocol.Version
		_ = json.NewEncoder(conn).Encode(reply)
	}
}

func team(version int) *protocol.Team {
	return &protocol.Team{Main: testMain, Version: version, Limit: 3, Budget: 2}
}

func startCore(t *testing.T, handle func(int, protocol.Request, net.Conn)) *mockCore {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "tm-")
	if err != nil {
		dir = t.TempDir()
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	t.Setenv("HOME", dir)
	t.Setenv("XDG_STATE_HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv(envTeamMain, testMain)
	t.Setenv(envTeamKey, testKey)
	state := filepath.Join(dir, "tracks-v4")
	if err := os.MkdirAll(state, 0700); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("unix", filepath.Join(state, "core.sock"))
	if err != nil {
		t.Skipf("cannot listen on a unix socket here: %v", err)
	}
	m := &mockCore{handle: handle}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				n := int(m.conns.Add(1))
				var buf bytes.Buffer
				var req protocol.Request
				if err := json.NewDecoder(io.TeeReader(conn, &buf)).Decode(&req); err != nil {
					return
				}
				m.mu.Lock()
				m.requests = append(m.requests, req)
				m.raw = append(m.raw, buf.Bytes())
				m.mu.Unlock()
				m.handle(n, req, conn)
			}()
		}
	}()
	return m
}

func (m *mockCore) ops() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var ops []string
	for _, r := range m.requests {
		ops = append(ops, r.Op)
	}
	return ops
}

type run struct {
	out, err string
	exit     int
	failure  error
}

func execTeam(t *testing.T, ctx context.Context, stdin io.Reader, args ...string) run {
	t.Helper()
	root := &cobra.Command{Use: "tracks-core-v4", SilenceUsage: true, SilenceErrors: true}
	root.AddCommand(newTeamCommand(ctx))
	var out, errOut bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetIn(stdin)
	root.SetArgs(append([]string{"team"}, args...))
	res := run{}
	old := teamExit
	teamExit = func(code int) { res.exit = code }
	defer func() { teamExit = old }()
	res.failure = root.ExecuteContext(ctx)
	res.out, res.err = out.String(), errOut.String()
	if res.failure != nil {
		res.err += res.failure.Error()
	}
	return res
}

func shortTimeouts(t *testing.T) {
	oldCall, oldStdin, oldPoll := callTimeout, stdinTimeout, waitPoll
	callTimeout, stdinTimeout, waitPoll = 300*time.Millisecond, 300*time.Millisecond, 10*time.Millisecond
	t.Cleanup(func() { callTimeout, stdinTimeout, waitPoll = oldCall, oldStdin, oldPoll })
}

type neverRead struct{ t *testing.T }

func (r neverRead) Read([]byte) (int, error) {
	r.t.Error("stdin was read")
	return 0, io.EOF
}

func TestOperationsSendTheirCommand(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  protocol.TeamCommand
	}{
		{"get", "", protocol.TeamCommand{}},
		{"dispatch", "", protocol.TeamCommand{}},
		{"plan", `{"version":0,"reason":"split","briefs":[{"id":"api","role":"side","objective":"o","criteria":"c","needs":[]}]}`,
			protocol.TeamCommand{Reason: "split", Briefs: []protocol.Brief{{ID: "api", Role: "side", Objective: "o", Criteria: "c"}}}},
		{"send", `{"to":"user","kind":"decision","text":"Ship?","options":["yes","no"],"reply_to":3}`,
			protocol.TeamCommand{To: "user", Kind: "decision", Text: "Ship?", Options: []string{"yes", "no"}, ReplyTo: 3}},
		{"report", `{"text":"done at abc"}`, protocol.TeamCommand{Text: "done at abc"}},
		{"accept", `{"assignment":"api","revision":"abc"}`, protocol.TeamCommand{Assignment: "api", Revision: "abc"}},
		{"cancel", `{"assignment":"api"}`, protocol.TeamCommand{Assignment: "api"}},
		{"release", `{"assignment":"api"}`, protocol.TeamCommand{Assignment: "api"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := startCore(t, replyWith(protocol.Reply{Team: team(7)}))
			var stdin io.Reader = strings.NewReader(tc.input)
			if tc.input == "" {
				stdin = neverRead{t}
			}
			res := execTeam(t, context.Background(), stdin, tc.name)
			if res.failure != nil {
				t.Fatalf("failed: %v", res.err)
			}
			if got := m.ops(); len(got) != 1 || got[0] != "team_"+tc.name {
				t.Fatalf("ops = %v", got)
			}
			req := m.requests[0]
			if req.Version != protocol.Version || req.ID != testMain {
				t.Fatalf("envelope = %+v", req)
			}
			if req.Team == nil || req.Team.Key != testKey {
				t.Fatalf("key not taken from the environment: %+v", req.Team)
			}
			got := *req.Team
			got.Key = ""
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("command = %+v, want %+v", got, tc.want)
			}
			if len(m.raw[0]) > teamRequestLimit {
				t.Fatalf("request is %d bytes", len(m.raw[0]))
			}
			var printed protocol.Team
			if err := json.Unmarshal([]byte(res.out), &printed); err != nil || printed.Version != 7 {
				t.Fatalf("stdout = %q (%v)", res.out, err)
			}
			if strings.Count(strings.TrimSuffix(res.out, "\n"), "\n") != 0 {
				t.Fatalf("stdout is not one line: %q", res.out)
			}
			if strings.Contains(res.out+res.err, testKey) {
				t.Fatal("key printed")
			}
		})
	}
}

func TestGetPrintsNullWhenNotEnabled(t *testing.T) {
	startCore(t, replyWith(protocol.Reply{}))
	res := execTeam(t, context.Background(), neverRead{t}, "get")
	if res.failure != nil || res.out != "null\n" {
		t.Fatalf("out %q err %q", res.out, res.err)
	}
}

func TestGetFingerprintGoesToStderrOnly(t *testing.T) {
	startCore(t, replyWith(protocol.Reply{Team: team(1)}))
	res := execTeam(t, context.Background(), neverRead{t}, "get", "--fingerprint")
	if !fingerprintPattern.MatchString(strings.TrimPrefix(strings.TrimSpace(res.err), "fingerprint ")) {
		t.Fatalf("stderr = %q", res.err)
	}
	if strings.Contains(res.out, "fingerprint") {
		t.Fatalf("stdout = %q", res.out)
	}
}

func TestNoArgumentsOrIdentityFlags(t *testing.T) {
	cmd := newTeamCommand(context.Background())
	var names []string
	for _, c := range cmd.Commands() {
		names = append(names, c.Name())
		if c.Example == "" || c.Short == "" {
			t.Errorf("%s lacks help or an example", c.Name())
		}
		if !strings.Contains(c.Example, "TRACKS_CORE") {
			t.Errorf("%s example does not show how to run it", c.Name())
		}
		for _, name := range []string{"key", "id", "main", "socket", "version"} {
			if c.Flags().Lookup(name) != nil {
				t.Errorf("%s has an identity flag --%s", c.Name(), name)
			}
		}
	}
	want := "accept cancel dispatch get plan release report send wait"
	if got := strings.Join(slices.Sorted(slices.Values(names)), " "); got != want {
		t.Fatalf("subcommands = %q, want %q (team_enable and team_answer are for the user)", got, want)
	}
	for _, env := range []string{envTeamMain, envTeamKey, "TRACKS_CORE", "64 KiB", "never retried"} {
		if !strings.Contains(cmd.Long, env) {
			t.Errorf("team help does not mention %s", env)
		}
	}
}

func TestEveryProtocolFieldIsReachable(t *testing.T) {
	fields := map[string]bool{}
	for _, op := range teamOps {
		for _, f := range op.fields {
			fields[f] = true
		}
	}
	typ := reflect.TypeOf(protocol.TeamCommand{})
	for i := range typ.NumField() {
		name, _, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ",")
		if name != "key" && !fields[name] {
			t.Errorf("TeamCommand.%s is not accepted by any command", name)
		}
	}
}

func TestRejectedInputNeverReachesCore(t *testing.T) {
	m := startCore(t, replyWith(protocol.Reply{Team: team(1)}))
	cases := map[string]struct{ args, input, want string }{
		"blank key":      {"report", `{"text":"x","key":""}`, `"key"`},
		"key":            {"report", `{"text":"x","key":"` + testKey + `"}`, `"key"`},
		"cased key":      {"report", `{"Key":"x","text":"x"}`, `"key"`},
		"kelvin key":     {"report", "{\"\u212aey\":\"x\"}", `"key"`},
		"unknown":        {"report", `{"text":"x","extra":1}`, "does not take"},
		"other op field": {"report", `{"text":"x","assignment":"api"}`, "does not take"},
		"cased field":    {"report", `{"Text":"x"}`, "does not take"},
		"duplicate":      {"report", `{"text":"x","text":"y"}`, "duplicate"},
		"trailing":       {"report", `{"text":"x"} {"text":"y"}`, "unexpected data"},
		"array":          {"report", `[]`, "JSON object"},
		"null":           {"report", `null`, "JSON object"},
		"empty":          {"report", "  \n", "empty input"},
		"truncated":      {"report", `{"text":`, "invalid JSON"},
		"wrong type":     {"plan", `{"briefs":"api"}`, "invalid input"},
		"brief key":      {"plan", `{"briefs":[{"id":"a","key":"x"}]}`, "invalid input"},
		"too large":      {"report", `{"text":"` + strings.Repeat("a", teamRequestLimit) + `"}`, "larger than"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			res := execTeam(t, context.Background(), strings.NewReader(tc.input), tc.args)
			if res.failure == nil || !strings.Contains(res.err, tc.want) {
				t.Fatalf("err = %q, want %q", res.err, tc.want)
			}
			if res.out != "" || strings.Contains(res.err, testKey) {
				t.Fatalf("out %q err %q", res.out, res.err)
			}
		})
	}
	if n := m.conns.Load(); n != 0 {
		t.Fatalf("Core was contacted %d times", n)
	}
}

func TestRequestAtTheLimit(t *testing.T) {
	m := startCore(t, replyWith(protocol.Reply{Team: team(1)}))
	overhead := len(`{"text":""}`)
	fits := `{"text":"` + strings.Repeat("a", 60000) + `"}`
	if res := execTeam(t, context.Background(), strings.NewReader(fits), "report"); res.failure != nil {
		t.Fatal(res.err)
	}
	if len(m.raw[0]) > teamRequestLimit {
		t.Fatalf("sent %d bytes", len(m.raw[0]))
	}
	// Input under the stdin limit whose envelope pushes the request past 64 KiB.
	big := `{"text":"` + strings.Repeat("a", teamRequestLimit-overhead) + `"}`
	res := execTeam(t, context.Background(), strings.NewReader(big), "report")
	if res.failure == nil || !strings.Contains(res.err, "Core accepts at most") {
		t.Fatalf("err = %q", res.err)
	}
	if m.conns.Load() != 1 {
		t.Fatal("oversize request was sent")
	}
}

func TestStdinThatNeverEnds(t *testing.T) {
	shortTimeouts(t)
	m := startCore(t, replyWith(protocol.Reply{Team: team(1)}))
	pr, pw := io.Pipe()
	defer pw.Close()
	start := time.Now()
	res := execTeam(t, context.Background(), pr, "report")
	if res.failure == nil || !strings.Contains(res.err, "no complete input") || time.Since(start) > 3*time.Second {
		t.Fatalf("err = %q after %s", res.err, time.Since(start))
	}
	if m.conns.Load() != 0 {
		t.Fatal("contacted Core")
	}
}

func TestMissingOrBadEnvironment(t *testing.T) {
	m := startCore(t, replyWith(protocol.Reply{Team: team(1)}))
	for name, env := range map[string]map[string]string{
		"no main":  {envTeamMain: ""},
		"no key":   {envTeamKey: ""},
		"bad main": {envTeamMain: "a b"},
		"bad key":  {envTeamKey: "bad\"key-value"},
	} {
		t.Run(name, func(t *testing.T) {
			for k, v := range env {
				t.Setenv(k, v)
			}
			res := execTeam(t, context.Background(), strings.NewReader(`{"text":"x"}`), "report")
			if res.failure == nil || strings.Contains(res.err, "bad\"key") {
				t.Fatalf("err = %q", res.err)
			}
		})
	}
	if m.conns.Load() != 0 {
		t.Fatal("contacted Core")
	}
}

func TestCoreErrorsAreShownWithoutTheKeyAndNotRetried(t *testing.T) {
	m := startCore(t, replyWith(protocol.Reply{Error: "bad key " + testKey + "\x1b[31m\nnot your assignment"}))
	res := execTeam(t, context.Background(), strings.NewReader(`{"assignment":"api"}`), "cancel")
	if res.failure == nil || !strings.Contains(res.err, "not your assignment") || !strings.Contains(res.err, redacted) {
		t.Fatalf("err = %q", res.err)
	}
	if strings.Contains(res.err, testKey) || strings.ContainsAny(res.err, "\x1b\n") {
		t.Fatalf("err = %q", res.err)
	}
	if m.conns.Load() != 1 {
		t.Fatalf("retried: %d connections", m.conns.Load())
	}
}

func TestInvalidReplies(t *testing.T) {
	cases := map[string]struct {
		handle func(int, protocol.Request, net.Conn)
		args   string
		want   string
	}{
		"version": {func(_ int, _ protocol.Request, c net.Conn) {
			_ = json.NewEncoder(c).Encode(protocol.Reply{Version: 99, Team: team(1)})
		}, "get", "API version 99"},
		"other team": {replyWith(protocol.Reply{Team: &protocol.Team{Main: "someone-else"}}), "get", "different team"},
		"no team":    {replyWith(protocol.Reply{}), "dispatch", "returned no team"},
		"garbage": {func(_ int, _ protocol.Request, c net.Conn) {
			io.WriteString(c, "not json")
		}, "get", "team_get"},
		"closed": {func(int, protocol.Request, net.Conn) {}, "dispatch", "outcome is unknown"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			m := startCore(t, tc.handle)
			res := execTeam(t, context.Background(), neverRead{t}, tc.args)
			if res.failure == nil || !strings.Contains(res.err, tc.want) || res.out != "" {
				t.Fatalf("out %q err %q", res.out, res.err)
			}
			if m.conns.Load() != 1 {
				t.Fatalf("retried: %d connections", m.conns.Load())
			}
		})
	}
}

func TestSlowCoreTimesOutOnce(t *testing.T) {
	shortTimeouts(t)
	release := make(chan struct{})
	defer close(release)
	m := startCore(t, func(int, protocol.Request, net.Conn) { <-release })
	start := time.Now()
	res := execTeam(t, context.Background(), strings.NewReader(`{"to":"main","kind":"message","text":"x"}`), "send")
	if res.failure == nil || !strings.Contains(res.err, "no reply within") || !strings.Contains(res.err, "not retried") {
		t.Fatalf("err = %q", res.err)
	}
	if time.Since(start) > 3*time.Second || m.conns.Load() != 1 {
		t.Fatalf("took %s, %d connections", time.Since(start), m.conns.Load())
	}
}

func TestSignalDuringAWrite(t *testing.T) {
	received := make(chan struct{})
	m := startCore(t, func(int, protocol.Request, net.Conn) { close(received); time.Sleep(5 * time.Second) })
	ctx, cancel := context.WithCancel(context.Background())
	go func() { <-received; cancel() }()
	res := execTeam(t, ctx, strings.NewReader(`{"text":"x"}`), "report")
	if res.failure == nil || !strings.Contains(res.err, "interrupted") || !strings.Contains(res.err, "not retried") {
		t.Fatalf("err = %q", res.err)
	}
	if m.conns.Load() != 1 {
		t.Fatal("retried")
	}
}

func TestCoreNotRunning(t *testing.T) {
	startCore(t, nil)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	res := execTeam(t, context.Background(), strings.NewReader(`{"text":"x"}`), "report")
	if res.failure == nil || !strings.Contains(res.err, "nothing was sent") || strings.Contains(res.err, testKey) {
		t.Fatalf("err = %q", res.err)
	}
}

func TestKeyInASnapshotIsHidden(t *testing.T) {
	leaky := team(1)
	leaky.Messages = []protocol.RelayEvent{{Number: 1, From: "api", To: "main", Kind: "message", Text: "my key is " + testKey}}
	startCore(t, replyWith(protocol.Reply{Team: leaky}))
	res := execTeam(t, context.Background(), neverRead{t}, "get")
	if strings.Contains(res.out, testKey) || !strings.Contains(res.out, redacted) {
		t.Fatalf("out = %q", res.out)
	}
}

func TestHTMLIsNotEscaped(t *testing.T) {
	tm := team(1)
	tm.Messages = []protocol.RelayEvent{{Number: 1, From: "a", To: "main", Kind: "message", Text: "a<b && c>d"}}
	startCore(t, replyWith(protocol.Reply{Team: tm}))
	res := execTeam(t, context.Background(), neverRead{t}, "get")
	if !strings.Contains(res.out, "a<b && c>d") {
		t.Fatalf("out = %q", res.out)
	}
}

func TestInterruptedBeforeAnything(t *testing.T) {
	startCore(t, replyWith(protocol.Reply{Team: team(1)}))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res := execTeam(t, ctx, neverRead{t}, "get")
	if res.failure == nil || !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatalf("err = %q", res.err)
	}
}
