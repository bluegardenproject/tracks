package core

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/apps/internal/profile"
	"github.com/bluegardenproject/tracks/packages/protocol"
)

func TestRefusesUnsafeProfile(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "core-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	paths := profile.Paths{State: dir, Socket: filepath.Join(dir, "core.sock")}
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := Run(ctx, paths, io.Discard); err == nil || !strings.Contains(err.Error(), "private state") {
		t.Fatalf("non-private profile: %v", err)
	}
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.Socket, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Run(ctx, paths, io.Discard); err == nil || !strings.Contains(err.Error(), "non-socket") {
		t.Fatalf("file at socket path: %v", err)
	}
	if got, err := os.ReadFile(paths.Socket); err != nil || string(got) != "keep" {
		t.Fatalf("socket path changed: %q, %v", got, err)
	}
}

func TestRejectRequestBeforeDispatch(t *testing.T) {
	for _, test := range []struct{ name, body, want string }{
		{"malformed", `not json`, "invalid"},
		{"missing version", `{"op":"start","argv":["/bin/true"]}`, "incompatible"},
		{"over limit", `{"version":1,"op":"start","argv":["` + strings.Repeat("a", 64<<10) + `"]}`, "EOF"},
		{"private operation", `{"version":1,"op":"snapshot"}`, "unknown operation"},
	} {
		t.Run(test.name, func(t *testing.T) {
			server, client := net.Pipe()
			defer client.Close()
			client.SetDeadline(time.Now().Add(3 * time.Second))
			go func() {
				defer server.Close()
				new(service).serve(server)
			}()
			go io.WriteString(client, test.body)
			var reply protocol.Reply
			if err := json.NewDecoder(client).Decode(&reply); err != nil {
				t.Fatal(err)
			}
			if reply.Version != protocol.Version || !strings.Contains(reply.Error, test.want) {
				t.Fatalf("unexpected rejection: %+v", reply)
			}
		})
	}
}
