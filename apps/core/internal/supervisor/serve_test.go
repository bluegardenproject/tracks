package supervisor

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPrivateSocketLifecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	r, w := io.Pipe()
	defer r.Close()
	done := make(chan error, 1)
	cmd := program(t, "printf ready; read -r line; printf 'received %s' \"$line\"")
	go func() {
		err := Run(ctx, w, cmd)
		w.CloseWithError(err)
		done <- err
	}()
	path, err := bufio.NewReader(r).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	path = strings.TrimSpace(path)
	dir := filepath.Dir(path)
	if info, err := os.Stat(dir); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("expected private socket directory: %v, %v", info, err)
	}
	connect := func() net.Conn {
		t.Helper()
		conn, err := net.DialTimeout("unix", path, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		conn.SetDeadline(time.Now().Add(2 * time.Second))
		return conn
	}
	visit := func(line string) response {
		t.Helper()
		conn := connect()
		defer conn.Close()
		if _, err := io.WriteString(conn, line+"\n"); err != nil {
			t.Fatal(err)
		}
		var reply response
		if err := json.NewDecoder(conn).Decode(&reply); err != nil {
			t.Fatal(err)
		}
		return reply
	}
	if r := visit(`bad json`); r.Error == "" {
		t.Fatal("accepted malformed request")
	}
	if r := visit(`{"op":"input","text":"test\n"}`); r.Error != "" {
		t.Fatal(r.Error)
	}
	for {
		r := visit(`{"op":"snapshot"}`)
		if r.ExitCode != nil {
			if *r.ExitCode != 0 || !strings.Contains(r.Screen, "received test") {
				t.Fatalf("incomplete final snapshot: %+v", r)
			}
			break
		}
		if r.Error != "" || ctx.Err() != nil {
			t.Fatalf("waiting for exit: %+v, %v", r, ctx.Err())
		}
		time.Sleep(10 * time.Millisecond)
	}

	// An incomplete request must not delay shutdown until the I/O deadline.
	conn := connect()
	defer conn.Close()
	if _, err := io.WriteString(conn, `{"op":`); err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown blocked by client")
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("socket directory left behind: %v", err)
	}
}
