package apps_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0700); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(data))
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "core.hooksPath=/dev/null", "-c", "user.name=Test", "-c", "user.email=test@example.org"}, args...)...)
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + dir, "PATH=/bin:/usr/bin", "GIT_CONFIG_NOSYSTEM=1"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %s, %v", args, out, err)
	}
	return strings.TrimSpace(string(out))
}

func setupAgent(t *testing.T, home string) string {
	for _, sub := range []string{"bin", "state/tracks", "source repo"} {
		if err := os.MkdirAll(filepath.Join(home, sub), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write(t, home+"/state/tracks/tracks.db", "unchanged")
	repo := home + "/source repo"
	git(t, repo, "init", "-q")
	write(t, repo+"/source", "original")
	write(t, repo+"/.gitignore", "ignored\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-qm", "base")
	write(t, repo+"/source", "local edits")
	write(t, repo+"/.git/hooks/post-checkout", "#!/bin/sh\ntouch \"$HOME/hook-ran\"\n")
	write(t, home+"/bin/claude", `#!/bin/sh
set -eu
if [ "$1" = -p ]; then
  test -z "${GH_TOKEN-}${TRACKS_ID-}"
  case "$*" in *--model\ preview-model*) ;; *) exit 1;; esac
  input=$(cat)
  case "$input" in *+fixture-change*) ;; *) exit 1;; esac
  echo reviewed >> "$HOME/reviews"
  echo "Fixture finding in source"
  exit
fi
test $# -eq 2 && test "$1" = --model && test "$2" = preview-model || exit 42
test -z "${TRACKS_ID-}${GIT_DIR-}${TMUX-}"
test -n "$TRACKS_STATION_ID"
case "$TRACKS_PLUGIN_CATALOGUE" in *github/reviewer*) ;; *) exit 1;; esac
test "$(cat source)" = original
stty -echo
echo "$$" >> "$HOME/launches"
pwd -P > "$HOME/cwd"
echo "Agent ready $$"
read -r line
echo "$line" >> "$HOME/requests"
echo "Working on $line"
while [ ! -f "$HOME/continue" ]; do sleep 0.05; done
echo "Finished $line while away"
touch "$HOME/done"
while read -r line; do echo "Reply from $$: $line"; done
`)
	write(t, home+"/bin/gh", `#!/bin/sh
set -eu
test "$1" = pr
case "$3" in
  https://github.com/example/repo/pull/7) sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa ;;
  https://github.com/example/repo/pull/8) sha=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb ;;
  *) exit 1 ;;
esac
case "$2" in
  view) printf '{"headRefOid":"%s","changedFiles":1,"url":"%s"}' "$sha" "$3" ;;
  diff) printf 'diff --git a/source b/source\n--- a/source\n+++ b/source\n@@ -1 +1 @@\n-old\n+fixture-change\n' ;;
  *) exit 1 ;;
esac
`)
	write(t, home+"/bin/agent", "#!/bin/sh\nexit 19\n")
	return repo
}

func exerciseTrack(t *testing.T, home, repo, socket string, send func(string), wait func(string) string, restartCore func(func())) {
	restart := func() {
		restartCore(func() {
			write(t, filepath.Join(home, "continue"), "")
			for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
				if _, err := os.Stat(filepath.Join(home, "done")); err == nil {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("agent stalled during downtime")
				}
			}
		})
	}
	call := func(req protocol.Request) protocol.Reply {
		t.Helper()
		req.Version = protocol.Version
		var r protocol.Reply
		if err := exchange(socket, req, &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	one := func() protocol.Session {
		t.Helper()
		r := call(protocol.Request{Op: "list"})
		if r.Error != "" || len(r.Sessions) != 1 || r.Sessions[0].Track == nil {
			t.Fatalf("expected one Track: %+v", r)
		}
		return r.Sessions[0]
	}
	send("\x1b[<0;8;10M\x1b[<0;8;10m")
	wait("Settings · Default")
	send("\r")
	wait("Station name")
	send("Ledger\r")
	wait("Settings · Ledger")
	send("\x1b[<0;17;2M\x1b[<0;17;2m")
	wait("+ Register repository")
	send("\r")
	wait("Register in Ledger")
	send("\r")
	wait("[✓]")
	send("\t\x1b[B\r")
	wait("Use global default")
	send("\x1b[B\r")
	wait("claude model")
	send("preview-model\r")
	wait("claude · preview-model")
	write(t, repo+"/plugin.yaml", read(t, "../docs/v4/examples/github/plugin.yaml"))
	send("\x1b[<0;43;2M\x1b[<0;43;2m")
	wait("+ Install local plugin")
	send("\r")
	wait("Inspect local plugin")
	send("\r")
	wait("github.pull-requests.read")
	wait("Install without enabling")
	send("\x1b[<0;10;5M\x1b[<0;10;5m")
	wait("[ ] github")
	if err := os.Remove(repo + "/plugin.yaml"); err != nil {
		t.Fatal(err)
	}
	send("\x1b[<0;10;6M\x1b[<0;10;6m")
	wait("Enable in Ledger")
	send("\x1b[B\r")
	wait("[✓] github")
	send("\x1b[<0;10;6M\x1b[<0;10;6m")
	wait("Approve github/review")
	wait("send its diff to Claude")
	send("\x1b[B\x1b[B\x1b[B\r")
	wait("Approve using gh authentication")
	send("\x1b[B\r")
	wait("[✓] github")
	send("\x1b")
	wait("No sessions yet")
	send("wledger\r")
	wait("Ledger · 0 sessions")
	send("/review\r")
	wait("Review Pull Request · Ledger")
	wait("Pull request URL")
	send("\x1b[200~https://github.com/example/repo/pull/7\x1b[201~")
	wait("repo/pull/7")
	send("\x1b[<0;13;37M\x1b[<0;13;37m")
	wait("Fixture finding in source")
	wait("Revision aaaaaaaaaa")
	wait("Independent reviewer · done")
	send("\x1b")
	wait("Ledger · 0 sessions · 1 run")
	send("\x1b[<0;8;37M\x1b[<0;8;37m")
	wait("New Track · Ledger")
	send("\x12")
	wait("Choose repository")
	send("\r")
	wait("Create Track")
	send("Release notes\r")
	wait("Agent ready")
	pid := read(t, home+"/launches")
	wait("Agent ready " + pid)
	s := one()
	tr := s.Track
	st, ok := call(protocol.Request{Op: "list"}).Settings.Station(s.StationID)
	if !ok || st.Name != "Ledger" || st.Inherited || tr.Model != "preview-model" || len(st.Repositories) != 1 || st.Repositories[0] != tr.Repo {
		t.Fatalf("Station defaults not applied: %+v %+v", st, tr)
	}
	for _, req := range []protocol.Request{
		{Op: "remove_station", StationID: st.ID},
		{Op: "create_track", Repository: tr.Repo},
		{Op: "register_repository", Dir: home},
		{Op: "set_agent", Engine: "claude", Model: "--invalid"},
		{Op: "start", StationID: "missing", Argv: []string{"/bin/true"}},
	} {
		if r := call(req); r.Error == "" {
			t.Fatalf("unexpected success for %+v", req)
		}
	}
	if tr.ID == "" || tr.ID == s.ID || tr.Name != "Release notes" || tr.Engine != "claude" || tr.Base != git(t, repo, "rev-parse", "HEAD") {
		t.Fatalf("unexpected identity: %+v", tr)
	}
	for _, req := range []protocol.Request{
		{Op: "register_repository", Dir: repo},
		{Op: "unassign_repository", Repository: tr.Repo},
	} {
		if r := call(req); r.Error != "" {
			t.Fatalf("Default Station operation %+v: %s", req, r.Error)
		}
	}
	real, err := filepath.EvalSymlinks(tr.Dir)
	if err != nil || read(t, home+"/cwd") != real || git(t, tr.Dir, "branch", "--show-current") != tr.Branch {
		t.Fatalf("incorrect worktree: %+v, %v", tr, err)
	}
	if r := call(protocol.Request{Op: "stop", ID: s.ID}); r.Error == "" {
		t.Fatal("generic stop bypassed Track cleanup")
	}
	send("feature\r")
	wait("Working on feature")
	send("\x02d")
	wait("Grand Central · 1")
	restart()
	enabled := call(protocol.Request{Op: "plugin_catalogue", StationID: st.ID})
	if enabled.Error != "" || len(enabled.Plugins) != 1 || enabled.Plugins[0].Name != "github" || len(enabled.Plugins[0].Contributions) != 3 ||
		enabled.Plugins[0].Contributions[2].ID != "github/review" || enabled.Plugins[0].Contributions[2].Inputs["pr"].Type != "url" {
		t.Fatalf("missing discovery after restart: %+v", enabled)
	}
	if r := call(protocol.Request{Op: "plugin_catalogue"}); r.Error != "" || len(r.Plugins) != 0 {
		t.Fatalf("plugin leaked into Default: %+v", r)
	}
	if got := one(); got.ID != s.ID || got.StationID != st.ID || *got.Track != *tr || got.State != "running" {
		t.Fatalf("identity changed: %+v %+v", got, got.Track)
	}
	wait("Ledger / Release notes")
	send("wdefault\r")
	wait("Default · 0 sessions")
	send("wledger\r")
	wait("Ledger · 1 sessions")
	send("\x1b[B\r")
	wait("Fixture finding in source")
	if read(t, home+"/reviews") != "reviewed" {
		t.Fatal("review replayed on restart")
	}
	send("x")
	wait("Remove local report")
	send("\x1b[B\r")
	wait("Ledger · 1 sessions")
	send("\r")
	wait("Finished feature while away")
	if read(t, home+"/launches") != pid || read(t, home+"/requests") != "feature" {
		t.Fatal("duplicated agent or request")
	}
	git(t, tr.Dir, "switch", "--detach")
	if r := call(protocol.Request{Op: "end_track", ID: s.ID}); !strings.Contains(r.Error, "restore the Track branch") {
		t.Fatalf("detached checkout: %+v", r)
	}
	git(t, tr.Dir, "switch", tr.Branch)
	git(t, tr.Dir, "update-index", "--assume-unchanged", "source")
	write(t, tr.Dir+"/source", "hidden change")
	if r := call(protocol.Request{Op: "end_track", ID: s.ID}); !strings.Contains(r.Error, "assume-unchanged") {
		t.Fatalf("hidden change: %+v", r)
	}
	git(t, tr.Dir, "update-index", "--no-assume-unchanged", "source")
	write(t, tr.Dir+"/source", "original")
	end := func() {
		send("\x02x")
		wait("Stop agent and remove clean worktree")
		send("\x1b[B\r")
	}
	for _, file := range []string{"ignored", "untracked", "source"} {
		write(t, filepath.Join(tr.Dir, file), "keep me")
		end()
		wait("save or move changes")
		if read(t, filepath.Join(tr.Dir, file)) != "keep me" || one().State != "running" {
			t.Fatal("unsafe cleanup")
		}
		send(file + "\r")
		wait("Reply from " + pid + ": " + file)
		if file != "source" {
			if err := os.Remove(filepath.Join(tr.Dir, file)); err != nil {
				t.Fatal(err)
			}
		}
	}
	git(t, tr.Dir, "commit", "-qam", "work")
	end()
	wait("Kept branch " + tr.Branch)
	wait("No sessions yet")
	if _, err := os.Stat(tr.Dir); !errors.Is(err, os.ErrNotExist) || git(t, repo, "show", tr.Branch+":source") != "keep me" {
		t.Fatal("lost commit or left worktree")
	}
	if read(t, repo+"/source") != "local edits" || read(t, home+"/state/tracks/tracks.db") != "unchanged" {
		t.Fatal("modified source or v3")
	}
	if _, err := os.Stat(home + "/hook-ran"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("checkout ran a source hook")
	}

	send("t")
	wait("Create Track")
	send("\t\t\x1b[C\r")
	wait("exited (19)")
	cursor := one().Track
	if cursor.Engine != "cursor" {
		t.Fatal("wrong engine")
	}
	dir, err := filepath.Abs("../docs/v4/examples/review-board")
	if err != nil {
		t.Fatal(err)
	}
	board := call(protocol.Request{Op: "inspect_plugin", Dir: dir})
	if board.Error != "" || board.Plugin == nil {
		t.Fatalf("review board: %+v", board)
	}
	for _, req := range []protocol.Request{
		{Op: "install_plugin", Dir: dir, Digest: board.Plugin.Digest},
		{Op: "enable_plugin", StationID: st.ID, Name: "review-board", Digest: board.Plugin.Digest},
		{Op: "grant_workflow", StationID: st.ID, Name: "review-board/pair", Digest: board.Plugin.Digest},
	} {
		if r := call(req); r.Error != "" {
			t.Fatalf("%s: %s", req.Op, r.Error)
		}
	}
	end()
	wait("No sessions yet")
	if strings.Contains(git(t, repo, "branch", "--list"), cursor.Branch) {
		t.Fatal("left unmodified branch")
	}
	exerciseBoard(t, home, send, wait, restart)
	write(t, home+"/bin/claude", "#!/missing/interpreter\n")
	for _, engine := range []string{"claude", "unknown"} {
		r := call(protocol.Request{Op: "create_track", Engine: engine, Dir: repo})
		if r.Error == "" {
			t.Fatalf("unexpected launch: %+v", r)
		}
	}
	if r := call(protocol.Request{Op: "list"}); r.Error != "" || len(r.Sessions) != 0 ||
		strings.Count(git(t, repo, "worktree", "list", "--porcelain"), "worktree ") != 1 ||
		strings.Count(git(t, repo, "branch", "--list"), "tracks-preview/") != 1 {
		t.Fatal("failed start left resources")
	}
}

func exerciseBoard(t *testing.T, home string, send func(string), wait func(string) string, restart func()) {
	t.Helper()
	send("/two\r")
	wait("Review two pull requests · Ledger")
	wait("Second pull request URL")
	send("\x1b[200~https://github.com/example/repo/pull/7\x1b[201~\t")
	send("\x1b[200~https://github.com/example/repo/pull/8\x1b[201~\r")
	wait("Review the evidence")
	wait("Fixture finding in source")
	send("\x1b[<0;29;37M\x1b[<0;29;37m")
	wait("Inspect evidence before deciding")
	send("\r")
	wait("Review evidence · left/inspect")
	send("d")
	wait("Review aaaaaaaaaa · accept-left")
	send("\x1b[B\r")
	wait("approved · accept-left")
	send("\x1b")
	wait("Ledger · 0 sessions · 1 run")
	restart()
	wait("Ledger · 0 sessions · 1 run")
	send("\r")
	wait("approved · accept-left")
	wait("Fixture finding in source")
	send("d\r")
	wait("Review evidence · right/inspect")
	send("d")
	wait("Review bbbbbbbbbb · accept-right")
	send("\x1b[B\r")
	wait("Review two pull requests · completed")
	if read(t, home+"/reviews") != "reviewed\nreviewed\nreviewed" {
		t.Fatal("missing or repeated review")
	}
	send("x\x1b[B\r")
	wait("No sessions yet")
}
