package core

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/bluegardenproject/tracks/apps/core/internal/store"
	"github.com/bluegardenproject/tracks/packages/protocol"
)

func TestPluginLifecycle(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "core.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	c := &service{db: db}
	call := func(req protocol.Request, want string) protocol.Reply {
		t.Helper()
		req.Version = protocol.Version
		r, err := c.call(req)
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Fatalf("%s %s: got %v, want %q", req.Op, req.Name, err, want)
		}
		return r
	}
	dir := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("../../../../docs/v4/examples", name, "plugin.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "plugin.yaml"), data, 0600); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	github, pair := dir("github"), dir("tracks-engineering")
	inspect := func(path string) *protocol.Plugin {
		t.Helper()
		p := call(protocol.Request{Op: "inspect_plugin", Dir: path}, "").Plugin
		if p == nil || p.Digest == "" {
			t.Fatal("missing inspection")
		}
		return p
	}
	install := func(path string, p *protocol.Plugin, want string) {
		t.Helper()
		call(protocol.Request{Op: "install_plugin", Dir: path, Digest: p.Digest}, want)
	}
	change := func(op, station string, p *protocol.Plugin, want string) {
		t.Helper()
		call(protocol.Request{Op: op, Name: p.Name, Digest: p.Digest, StationID: station}, want)
	}
	catalogue := func(station string) []protocol.Plugin {
		t.Helper()
		return call(protocol.Request{Op: "plugin_catalogue", StationID: station}, "").Plugins
	}
	call(protocol.Request{Op: "inspect_plugin", Dir: pair}, "missing plugin github")
	call(protocol.Request{Op: "inspect_plugin", Dir: "."}, "absolute")
	call(protocol.Request{Op: "plugin_catalogue", StationID: "missing"}, "unknown Station")
	first := inspect(github)
	install(github, first, "")
	old := inspect(pair)
	change("remove_plugin", "", first, "")
	path := filepath.Join(github, "plugin.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.ReplaceAll(string(data), "agent.invoke", "agent.review")), 0600); err != nil {
		t.Fatal(err)
	}
	install(github, first, "inspect")
	current := inspect(github)
	install(github, current, "")
	install(github, current, "already installed")
	install(pair, old, "inspect")
	consumer := inspect(pair)
	install(pair, consumer, "")
	if len(catalogue("")) != 0 {
		t.Fatal("install enabled a plugin")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	st := call(protocol.Request{Op: "create_station", Name: "Test"}, "").StationID
	change("enable_plugin", st, first, "changed")
	change("enable_plugin", st, consumer, "enable github")
	change("enable_plugin", st, current, "")
	change("enable_plugin", st, consumer, "")
	change("enable_plugin", st, consumer, "")
	change("disable_plugin", st, current, "disable tracks-engineering")
	change("remove_plugin", "", consumer, "all Stations")
	change("remove_plugin", "", current, "remove tracks-engineering")
	settings := call(protocol.Request{Op: "list"}, "").Settings
	station, ok := settings.Station(st)
	if !ok || len(settings.Plugins) != 2 || settings.Plugins[0] != current.PluginRef || !slices.Equal(station.Plugins, []string{"github", "tracks-engineering"}) {
		t.Fatalf("summary: %+v", settings)
	}
	got := catalogue(st)
	if len(catalogue("")) != 0 || len(got) != 2 || got[1].Digest != consumer.Digest ||
		!slices.Equal(got[1].Contributions[1].Permissions, []string{"agent.review", "github.pull-requests.read"}) {
		t.Fatalf("unexpected catalogue: %+v", got)
	}
	change("disable_plugin", st, consumer, "")
	var wg sync.WaitGroup
	for _, req := range []protocol.Request{
		{Op: "disable_plugin", Name: current.Name, Digest: current.Digest},
		{Op: "enable_plugin", Name: consumer.Name, Digest: consumer.Digest},
	} {
		wg.Go(func() {
			req.StationID = st
			if _, err := c.plugins(req); err != nil && !strings.Contains(err.Error(), "requires") {
				t.Errorf("concurrent change: %v", err)
			}
		})
	}
	wg.Wait()
	if n := len(catalogue(st)); n != 0 && n != 2 {
		t.Fatal("concurrent changes broke the dependency chain")
	}
	call(protocol.Request{Op: "remove_station", StationID: st}, "")
	change("remove_plugin", "", consumer, "")
	change("remove_plugin", "", current, "")
	if len(call(protocol.Request{Op: "list"}, "").Settings.Plugins) != 0 {
		t.Fatal("plugins left after removal")
	}
}
