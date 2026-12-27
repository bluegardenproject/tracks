package main

import (
	"bytes"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

// buildCore builds the real executable once per test, so main's wiring, the
// process environment and exit statuses are what an agent sees.
func buildCore(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("builds the executable")
	}
	bin := filepath.Join(t.TempDir(), "tracks-core-v4")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	return bin
}

func runBinary(t *testing.T, bin, stdin string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Stdin = strings.NewReader(stdin)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code = exit.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return out.String(), errOut.String(), code
}

func TestBinaryTeamCommands(t *testing.T) {
	bin := buildCore(t)
	m := startCore(t, replyWith(protocol.Reply{Team: team(3)}))

	out, errOut, code := runBinary(t, bin, "", "team", "get")
	if code != 0 || !strings.Contains(out, `"version":3`) || errOut != "" {
		t.Fatalf("get: %d %q %q", code, out, errOut)
	}
	_, errOut, code = runBinary(t, bin, `{"text":"x","key":""}`, "team", "report")
	if code != 1 || !strings.Contains(errOut, `"key"`) || strings.Contains(errOut, testKey) {
		t.Fatalf("report with key: %d %q", code, errOut)
	}
	_, errOut, code = runBinary(t, bin, "", "team", "enable")
	if code != 1 || !strings.Contains(errOut, "unknown command") {
		t.Fatalf("team enable: %d %q", code, errOut)
	}
	if got := m.ops(); len(got) != 1 {
		t.Fatalf("ops = %v", got)
	}

	help, _, code := runBinary(t, bin, "", "team", "--help")
	if code != 0 {
		t.Fatalf("help exit %d", code)
	}
	for _, want := range []string{"get", "plan", "send", "report", "accept", "cancel", "dispatch", "release", "wait", envTeamKey, "never retried"} {
		if !strings.Contains(help, want) {
			t.Errorf("team --help lacks %q", want)
		}
	}
	for _, strange := range []string{"team_enable", "team_answer", "answer "} {
		if strings.Contains(help, "\n  "+strange) {
			t.Errorf("team --help lists %q", strange)
		}
	}
	help, _, _ = runBinary(t, bin, "", "team", "plan", "--help")
	if !strings.Contains(help, "Examples:") || !strings.Contains(help, `"briefs"`) {
		t.Errorf("team plan --help: %s", help)
	}
}

func TestBinaryWaitExitStatusAndSignal(t *testing.T) {
	bin := buildCore(t)
	m := startCore(t, replyWith(protocol.Reply{Team: team(1)}))

	start := time.Now()
	out, errOut, code := runBinary(t, bin, "", "team", "wait", "--timeout", "1s")
	if code != 2 || out != "" || !strings.Contains(errOut, "no change within 1s") || time.Since(start) > 5*time.Second {
		t.Fatalf("timeout: %d %q %q", code, out, errOut)
	}

	before := len(m.ops())
	if before != 1 {
		t.Fatalf("a one-second wait should not poll again at its deadline: %v", m.ops())
	}
	cmd := exec.Command(bin, "team", "wait", "--timeout", "1m")
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Second); len(m.ops()) == before; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			t.Fatalf("wait did not contact Core: %s", errBuf.String())
		}
	}
	_ = cmd.Process.Signal(syscall.SIGTERM)
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 || !strings.Contains(errBuf.String(), "interrupted") {
			t.Fatalf("after SIGTERM: %v %q", err, errBuf.String())
		}
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("wait ignored SIGTERM")
	}
}
