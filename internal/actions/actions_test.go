package actions

import (
	"slices"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/golden"
	"github.com/bluegardenproject/tracks/internal/mergeplan"
	"github.com/bluegardenproject/tracks/internal/track"
)

var updates = []mergeplan.Update{mergeplan.UpdateMerge, mergeplan.UpdateRebase, mergeplan.UpdateCheck}

const checkCommand = "gh api repos/<owner>/<name> --jq '{squash: .allow_squash_merge, merge: .allow_merge_commit, rebase: .allow_rebase_merge}'"

func TestPromptsMatchGolden(t *testing.T) {
	const url = "https://github.com/acme/api/pull/23"
	for _, engine := range []string{"claude", "cursor"} {
		for _, update := range updates {
			name := engine + "." + string(update)
			text, ok := Prompt(engine, url, true, update)
			if !ok {
				t.Fatalf("no prompt for %s", engine)
			}
			if !strings.Contains(text, url) {
				t.Errorf("the %s prompt doesn't name the PR: %q", name, text)
			}
			golden.Check(t, "testdata/pr-comments."+name+".golden", text)
			own, _ := Prompt(engine, url, false, update)
			if !strings.HasPrefix(own, text+" ") {
				t.Errorf("the %s prompt replying on its own should be the asking one and more: %q", name, own)
			}
			if update == mergeplan.UpdateMerge {
				golden.Check(t, "testdata/pr-comments."+engine+".own-replies.golden", own)
			}
		}
	}
	if _, ok := Prompt("codex", url, true, mergeplan.UpdateMerge); ok {
		t.Error("an engine without a prompt got one")
	}
}

func TestPromptsSayHowToUpdate(t *testing.T) {
	const url = "https://github.com/acme/api/pull/23"
	merge, _ := Prompt("claude", url, true, mergeplan.UpdateMerge)
	for _, want := range []string{"new commit", "no `--amend`", "no force-push", "plain `git push`"} {
		if !strings.Contains(merge, want) {
			t.Errorf("merge mode lacks %q: %q", want, merge)
		}
	}
	rebase, _ := Prompt("claude", url, true, mergeplan.UpdateRebase)
	if !strings.Contains(rebase, "leave the force-push to your main track") || strings.Contains(rebase, "plain `git push`") {
		t.Errorf("rebase mode: %q", rebase)
	}
	if check, _ := Prompt("claude", url, true, mergeplan.UpdateCheck); !strings.Contains(check, checkCommand) {
		t.Errorf("unknown mode doesn't have the agent check the repo: %q", check)
	}
}

func TestRange(t *testing.T) {
	if i, ok := ParseRange(Range(12)); !ok || i != 12 {
		t.Errorf("ParseRange(Range(12)) = %d, %v", i, ok)
	}
	for _, name := range []string{"", "window", "pr:", "pr:-1", "pr:x"} {
		if _, ok := ParseRange(name); ok {
			t.Errorf("ParseRange(%q) took it for a button", name)
		}
	}
	if len(Range(9999)) > 15 {
		t.Error("a range name is longer than tmux's 15 bytes")
	}
}

func TestLabel(t *testing.T) {
	for _, tc := range []struct {
		b     Button
		multi bool
		want  string
	}{
		{Button{Repo: "acme/tracks", Number: 23, Comments: Comments{Open: 4}}, false, "PR #23 · solve 4 comments"},
		{Button{Repo: "acme/tracks", Number: 23, Comments: Comments{Open: 1}}, false, "PR #23 · solve 1 comment"},
		{Button{Repo: "acme/tracks", Number: 12, Comments: Comments{Open: 1}}, true, "tracks#12 · solve 1 comment"},
		{Button{Repo: "acme/predictions-live-app", Number: 23, Comments: Comments{Open: 4}}, true, "predictions-li…#23 · solve 4 comments"},
		{Button{Repo: "acme/tracks", Number: 23, Comments: Comments{Open: 4, Sent: true}}, false, "PR #23 · sent to the agent"},
	} {
		if got := tc.b.Label(tc.multi); got != tc.want {
			t.Errorf("Label = %q, want %q", got, tc.want)
		}
	}
}

func TestRender(t *testing.T) {
	got := Render([]Button{
		{Index: 0, Repo: "a/b", Number: 3, Comments: Comments{Open: 2}},
		{Index: 2, Repo: "a/b", Number: 7, Comments: Comments{Open: 1, Sent: true}},
	}, false)
	if !strings.Contains(got, "#[range=user|pr:0]") || strings.Contains(got, "range=user|pr:2") {
		t.Errorf("only the unsent button is a range: %s", got)
	}
	if !strings.Contains(got, "PR ##3 · solve 2 comments") || !strings.Contains(got, "PR ##7 · sent to the agent") {
		t.Errorf("the labels aren't escaped for tmux: %s", got)
	}
	if Render(nil, false) != "" {
		t.Error("no buttons render something")
	}
}

func TestCommentsNext(t *testing.T) {
	for _, tc := range []struct {
		name string
		was  Comments
		open int
		want Comments
	}{
		{"new comments", Comments{}, 3, Comments{Open: 3}},
		{"answering", Comments{Open: 3, Sent: true}, 2, Comments{Open: 2, Sent: true}},
		{"unchanged", Comments{Open: 3, Sent: true}, 3, Comments{Open: 3, Sent: true}},
		{"more came in", Comments{Open: 2, Sent: true}, 4, Comments{Open: 4}},
		{"all answered", Comments{Open: 2, Sent: true}, 0, Comments{}},
	} {
		if got := tc.was.Next(tc.open); got != tc.want {
			t.Errorf("%s: %+v.Next(%d) = %+v, want %+v", tc.name, tc.was, tc.open, got, tc.want)
		}
	}
}

func TestRenderTakesVariantsInTurn(t *testing.T) {
	variants := func(buttons []Button) []int {
		var got []int
		out := Render(buttons, false)
		for _, part := range strings.Split(out, "#[range=user|")[1:] {
			for v := 1; v <= Variants; v++ {
				if strings.Contains(part, "#{"+VariantBg(v)+"}") {
					got = append(got, v)
				}
			}
		}
		return got
	}
	button := func(index int, sent bool) Button {
		return Button{Index: index, Repo: "a/b", Number: index + 1, Comments: Comments{Open: 1, Sent: sent}}
	}

	// The track's 7th and 15th PRs, which once both took variant 3.
	if got := variants([]Button{button(6, false), button(14, false)}); !slices.Equal(got, []int{1, 2}) {
		t.Errorf("two buttons took variants %v, want [1 2]", got)
	}
	var six []Button
	for i := range 6 {
		six = append(six, button(i*3, false))
	}
	if got := variants(six); !slices.Equal(got, []int{1, 2, 3, 4, 1, 2}) {
		t.Errorf("six buttons took variants %v, want them in turn, starting over after four", got)
	}
	if got := variants([]Button{button(0, false), button(1, true), button(2, false)}); !slices.Equal(got, []int{1, 2}) {
		t.Errorf("around a sent one, buttons took variants %v; want [1 2], the sent one taking none", got)
	}
}

func TestTrainHeader(t *testing.T) {
	want := "#[align=left] reviewer-1 · Reviewer  #{E:@b}#[align=right]" +
		"#[range=user|train-hide]#[bg=#{@tracks_button5_bg}]#[fg=#{@tracks_button5_text}] Hide #[norange default] " +
		"#[range=user|train-end]#[bg=#{@tracks_button2_bg}]#[fg=#{@tracks_button2_text}] End train #[norange default] "
	if got := TrainHeader("reviewer-1", "Reviewer", "@b"); got != want {
		t.Errorf("TrainHeader = %s", got)
	}
	if len(HideTrainRange) > 15 || len(EndTrainRange) > 15 {
		t.Error("tmux cuts a range's name at 15 bytes")
	}
}

func TestBadges(t *testing.T) {
	want := "#[bg=#{@tracks_badge_info_bg}]#[fg=#{@tracks_badge_info_text}] done #[default] " +
		"#[bg=#{@tracks_badge_danger_bg}]#[fg=#{@tracks_badge_danger_text}] blocked #[default]"
	blocked := track.Status{ID: "blocked", Label: "blocked", Badge: track.BadgeDanger}
	if got := Badges(track.Done, track.Status{}, blocked); got != want {
		t.Errorf("Badges = %s", got)
	}
}
