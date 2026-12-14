package cli

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/review"
	"github.com/bluegardenproject/tracks/internal/rpc"
	"github.com/bluegardenproject/tracks/internal/track"
)

func TestSideRequest(t *testing.T) {
	req, err := sideRequest(sideNewFlags{task: "x", name: "relay-store", repos: []string{"api"}}, " Store the relay\n")
	if err != nil {
		t.Fatal(err)
	}
	if !req.Side || req.Kind != track.Work || req.Prompt != "Store the relay" || req.Name != "relay-store" || !req.NoDraft ||
		len(req.Repos) != 1 || req.Parent != "" {
		t.Errorf("request %+v", req)
	}
	for _, f := range []sideNewFlags{{}, {task: "a", model: "opus"}, {task: "a", on: "track", pr: "https://github.com/o/r/pull/1"}} {
		if _, err := sideRequest(f, f.task); err == nil {
			t.Errorf("%+v made a request", f)
		}
	}
	reqPR, err := sideRequest(sideNewFlags{task: "x", pr: " https://github.com/o/r/pull/42 "}, "Continue PR")
	if err != nil || reqPR.PR != "https://github.com/o/r/pull/42" {
		t.Errorf("sideRequest with --pr = %+v, %v", reqPR, err)
	}
}

func TestSideNewTakesOneTask(t *testing.T) {
	t.Setenv("TRACKS_ID", "20261125-100000-aaaaaa")
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv(review.EnvMarker, "")
	cmd := newSideCmd()
	cmd.SetArgs([]string{"new", "--task", "x", "--task-file", "-"})
	cmd.SetIn(strings.NewReader("y"))
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "--task or --task-file") {
		t.Errorf("both --task and --task-file: %v, want an error naming them", err)
	}
	t.Setenv(review.EnvMarker, "1")
	cmd = newSideCmd()
	cmd.SetArgs([]string{"list"})
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	if err := cmd.Execute(); !errors.Is(err, review.ErrAlreadyReviewing) {
		t.Errorf("tracks side under the review marker: %v, want a refusal", err)
	}
	if got, err := readTask(strings.NewReader("From stdin"), sideNewFlags{taskFile: "-"}); err != nil || got != "From stdin" {
		t.Errorf("--task-file -: %q, %v", got, err)
	}
}

func TestPrintSides(t *testing.T) {
	var b bytes.Buffer
	if err := printSides(&b, nil); err != nil || b.String() != "No side tracks.\n" {
		t.Errorf("no side tracks: %q, %v", b.String(), err)
	}
	b.Reset()
	err := printSides(&b, []rpc.SideTrack{
		{Name: "relay-store", Handle: "side-000123", Status: "active"},
		{Name: "relay-cli", Handle: "side-000456", Status: "done", PR: "PR open", PRs: []string{"https://github.com/o/r/pull/231"},
			Waits: []int64{371, 375}},
	})
	want := "NAME         HANDLE        STATUS  WAITS FOR                   PR\n" +
		"relay-store  @side-000123  active  -                           -\n" +
		"relay-cli    @side-000456  done    your answers to #371, #375  PR open https://github.com/o/r/pull/231\n"
	if err != nil || b.String() != want {
		t.Errorf("got\n%s\nwant\n%s", b.String(), want)
	}
}

func TestSideNewPRNeedsALink(t *testing.T) {
	t.Setenv("TRACKS_ID", "20261125-100000-aaaaaa")
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv(review.EnvMarker, "")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--pr", "--task-file", "brief.md"}, "--pr expects a pull request link, got --task-file"},
		{[]string{"--pr", "--task", "x"}, "--pr expects a pull request link, got --task"},
		{[]string{"--pr", "", "--task", "x"}, "--pr expects a pull request link, got "},
		{[]string{"--pr", "42", "--task", "x"}, "--pr expects a pull request link, got 42"},
		{[]string{"--pr=https://example.com/o/r/pull/1", "--task", "x"}, "--pr expects a pull request link, got https://example.com/o/r/pull/1"},
	} {
		cmd := newSideCmd()
		cmd.SetArgs(append([]string{"new"}, tc.args...))
		cmd.SetOut(io.Discard)
		cmd.SetErr(io.Discard)
		if err := cmd.Execute(); err == nil || err.Error() != tc.want {
			t.Errorf("side new %v: %v, want %q", tc.args, err, tc.want)
		}
	}
	for _, link := range []string{"https://github.com/o/r/pull/42", " https://github.com/o/r/pull/42/files "} {
		if err := checkPRFlag(link); err != nil {
			t.Errorf("checkPRFlag(%q) = %v, want a link accepted", link, err)
		}
	}
}
