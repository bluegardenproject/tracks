package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/rpc"
)

// trainStartTool is the train_start tool of a track's agent, whose
// daemon is a fake on a socket that answers every call with a started
// train and sends what it was asked to requests.
func trainStartTool(t *testing.T) (call func(args string) (string, error), requests chan rpc.Request, schema map[string]any, description string) {
	t.Helper()
	dir, err := os.MkdirTemp("", "tr")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	socket := filepath.Join(dir, "d.sock")
	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	requests = make(chan rpc.Request, 4)
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			var req rpc.Request
			if err := json.NewDecoder(bufio.NewReader(conn)).Decode(&req); err == nil {
				requests <- req
				_ = json.NewEncoder(conn).Encode(rpc.Reply{Result: json.RawMessage(`{"handle":"daily-errors","kind":"datadog/investigate","engine":"Claude Code"}`)})
			}
			conn.Close()
		}
	}()
	for _, tool := range mcpTools(mcpEnv{Token: "tok", Track: "t1"}, socket, "tracks") {
		if tool.Name == "train_start" {
			return func(args string) (string, error) { return tool.Call(context.Background(), json.RawMessage(args)) }, requests, tool.Schema, tool.Description
		}
	}
	t.Fatal("no train_start tool")
	return
}

func TestTrainStartToolTakesATitle(t *testing.T) {
	call, requests, schema, description := trainStartTool(t)
	title := schema["properties"].(map[string]any)["title"].(map[string]any)
	const want = `a short name for what this train is for, with the ticket key when there is one, such as "daily errors" or "LIVE-12345 bug report"; give one each time`
	if title["description"] != want || title["type"] != "string" {
		t.Errorf("title property = %v", title)
	}
	if !strings.HasSuffix(description, " Give each train a title.") {
		t.Errorf("description %q", description)
	}
	if required := schema["required"].([]string); len(required) != 2 {
		t.Errorf("required %v: a title is optional", required)
	}
	out, err := call(`{"kind":"datadog/investigate","task":"Look.","title":"daily errors"}`)
	if err != nil || !strings.HasPrefix(out, "Started @daily-errors ") {
		t.Fatalf("call = %q, %v", out, err)
	}
	var params rpc.TrainStartParams
	req := <-requests
	if err := json.Unmarshal(req.Params, &params); err != nil || req.Method != rpc.TrainStart ||
		params.Kind != "datadog/investigate" || params.Task != "Look." || params.Title != "daily errors" {
		t.Errorf("the daemon was asked %s %+v, %v", req.Method, params, err)
	}
	if _, err := call(`{"kind":"datadog/investigate","task":"Look."}`); err != nil {
		t.Fatal(err)
	}
	req = <-requests
	params = rpc.TrainStartParams{}
	if err := json.Unmarshal(req.Params, &params); err != nil || params.Title != "" {
		t.Errorf("without a title the daemon was asked %+v, %v", params, err)
	}
}

func TestTrainStartHasATitleFlag(t *testing.T) {
	if f := newTrainStartCmd().Flags().Lookup("title"); f == nil || f.DefValue != "" {
		t.Errorf("--title flag: %+v", f)
	}
}

func TestTrainTablesShowLabels(t *testing.T) {
	var b strings.Builder
	trains := []rpc.Train{
		{Handle: "daily-errors", Label: "[Acme Logs] daily errors", Agent: "datadog/investigate", Status: "active"},
		{Handle: "reviewer-527192", Label: "reviewer-527192", Agent: "Reviewer", Status: "done", Outcome: "pass"},
	}
	if err := printTrains(&b, trains); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(b.String(), "\n"), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "NAME") || !strings.HasSuffix(lines[0], "LABEL") ||
		!strings.HasPrefix(lines[1], "daily-errors") || !strings.HasSuffix(lines[1], "[Acme Logs] daily errors") ||
		!strings.HasSuffix(lines[2], "-") {
		t.Errorf("trains:\n%s", b.String())
	}
	b.Reset()
	if err := printTrains(&b, trains[1:]); err != nil || strings.Contains(b.String(), "LABEL") {
		t.Errorf("a table with no labels has a column for them:\n%s", b.String())
	}

	b.Reset()
	members := []rpc.Member{
		{Handle: "track", Agent: "Track", Status: "active"},
		{Handle: "daily-errors", Label: "[Acme Logs] daily errors", Agent: "datadog/investigate", Status: "active"},
	}
	if err := printMembers(&b, members); err != nil {
		t.Fatal(err)
	}
	lines = strings.Split(strings.TrimRight(b.String(), "\n"), "\n")
	if len(lines) != 3 || !strings.HasSuffix(lines[0], "LABEL") || !strings.HasPrefix(lines[2], "@daily-errors") ||
		!strings.HasSuffix(lines[2], "[Acme Logs] daily errors") || !strings.HasSuffix(lines[1], "-") {
		t.Errorf("who:\n%s", b.String())
	}
	b.Reset()
	if err := printMembers(&b, members[:1]); err != nil || strings.Contains(b.String(), "LABEL") {
		t.Errorf("a table with no labels has a column for them:\n%s", b.String())
	}
}

func TestFormatTrainKinds(t *testing.T) {
	if got := formatTrainKinds(nil); !strings.Contains(got, "No plugin trains can be started") {
		t.Errorf("none: %q", got)
	}
	got := formatTrainKinds([]rpc.TrainKind{
		{Name: "acme/logs", Plugin: "Acme logs", Lifecycle: "one-shot", RequiresMCP: []string{"datadog", "claude.ai Slack"}},
		{Name: "acme/review", Plugin: "acme"},
	})
	const want = "acme/logs\n  plugin: Acme logs, one-shot\n  covers MCP servers: datadog, claude.ai Slack\n\nacme/review\n  plugin: acme\n"
	if got != want {
		t.Errorf("formatTrainKinds =\n%q\nwant\n%q", got, want)
	}
}

func TestTrainKindsToolAsksTheDaemon(t *testing.T) {
	dir, err := os.MkdirTemp("", "tk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	socket := filepath.Join(dir, "d.sock")
	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	methods := make(chan string, 2)
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			var req rpc.Request
			if err := json.NewDecoder(bufio.NewReader(conn)).Decode(&req); err == nil {
				methods <- req.Method
				_ = json.NewEncoder(conn).Encode(rpc.Reply{Result: json.RawMessage(`{"kinds":[{"name":"acme/logs","plugin":"Acme","requires_mcp":["datadog"]}]}`)})
			}
			conn.Close()
		}
	}()
	for _, tool := range mcpTools(mcpEnv{Token: "tok", Track: "t1"}, socket, "tracks") {
		if tool.Name != "train_kinds" {
			continue
		}
		out, err := tool.Call(context.Background(), json.RawMessage(`{}`))
		if err != nil || !strings.HasPrefix(out, "acme/logs\n") || !strings.Contains(out, "datadog") {
			t.Errorf("train_kinds = %q, %v", out, err)
		}
		if m := <-methods; m != rpc.TrainKinds {
			t.Errorf("asked the daemon %s", m)
		}
		return
	}
	t.Fatal("no train_kinds tool")
}
