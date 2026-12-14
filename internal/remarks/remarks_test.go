package remarks

import (
	"testing"
	"time"
)

func TestIgnored(t *testing.T) {
	for _, tc := range []struct {
		login string
		extra []string
		want  bool
	}{
		{"github-actions", nil, true},
		{"github-actions[bot]", nil, true},
		{"Dependabot", nil, true},
		{"codecov-commenter", nil, true},
		{"wiz-inc[bot]", nil, true},
		{"Wiz-Inc", nil, true},
		{"semgrep-app[bot]", nil, true},
		{"gitguardian[bot]", nil, true},
		{"snyk-io[bot]", nil, true},
		{"mend-bolt-for-github[bot]", nil, true},
		{"wiz", nil, false},
		{"wiz-inc-fan", nil, false},
		{"alice", nil, false},
		{"acme-preview", nil, false},
		{"acme-preview", []string{"acme-preview"}, true},
		{"acme-preview[bot]", []string{"Acme-Preview"}, true},
		{"acme-deploy-bot", []string{"acme-*"}, true},
		{"alice", []string{"", "acme-*"}, false},
		{"", []string{"", "[bot]", " "}, false},
	} {
		if got := Ignored(tc.login, tc.extra); got != tc.want {
			t.Errorf("Ignored(%q, %q) = %v, want %v", tc.login, tc.extra, got, tc.want)
		}
	}
}

func TestWaiting(t *testing.T) {
	at := func(m int) time.Time { return time.Date(2026, 12, 9, 10, m, 0, 0, time.UTC) }
	for _, tc := range []struct {
		name  string
		all   []Remark
		extra []string
		want  int
	}{
		{"none", nil, nil, 0},
		{"a person's comment", []Remark{{Author: "alice", At: at(1)}}, nil, 1},
		{"two people", []Remark{{Author: "alice", At: at(1)}, {Author: "bob", At: at(2)}}, nil, 2},
		{"answered by the author", []Remark{{Author: "alice", At: at(1)}, {Author: "me", At: at(2), Own: true}}, nil, 0},
		{"answered by a reply in a thread", []Remark{{Author: "alice", At: at(1)}, {Author: "me", At: at(3), Own: true}}, nil, 0},
		{"new after the author's reply", []Remark{{Author: "alice", At: at(1)}, {Author: "me", At: at(2), Own: true}, {Author: "bob", At: at(3)}}, nil, 1},
		{"the author's own words alone", []Remark{{Author: "me", At: at(1), Own: true}}, nil, 0},
		{"at the same moment", []Remark{{Author: "alice", At: at(1)}, {Author: "me", At: at(1), Own: true}}, nil, 0},
		{"a status bot", []Remark{{Author: "github-actions", At: at(1)}, {Author: "codecov", At: at(2)}}, nil, 0},
		{"a scanner's summary comment", []Remark{{Author: "wiz-inc[bot]", At: at(1)}, {Author: "semgrep-app", At: at(2)}}, nil, 0},
		{"a scanner's summary beside a person's comment", []Remark{{Author: "wiz-inc", At: at(1)}, {Author: "alice", At: at(2)}}, nil, 1},
		{"a status bot of the user's", []Remark{{Author: "acme-preview", At: at(1)}, {Author: "alice", At: at(2)}}, []string{"acme-preview"}, 1},
		{"a status bot doesn't answer", []Remark{{Author: "alice", At: at(1)}, {Author: "github-actions", At: at(2)}}, nil, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Waiting(tc.all, tc.extra); got != tc.want {
				t.Errorf("Waiting = %d, want %d", got, tc.want)
			}
		})
	}
}
