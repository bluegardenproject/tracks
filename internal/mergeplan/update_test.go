package mergeplan

import "testing"

func TestBranchUpdate(t *testing.T) {
	cases := []struct {
		name    string
		allowed AllowedMethods
		known   bool
		want    Update
	}{
		{"squash only", AllowedMethods{Squash: true}, true, UpdateMerge},
		{"merge commits only", AllowedMethods{Merge: true}, true, UpdateMerge},
		{"squash and merge", AllowedMethods{Squash: true, Merge: true}, true, UpdateMerge},
		{"all three", AllowedMethods{Rebase: true, Squash: true, Merge: true}, true, UpdateMerge},
		{"rebase and squash", AllowedMethods{Rebase: true, Squash: true}, true, UpdateMerge},
		{"rebase and merge", AllowedMethods{Rebase: true, Merge: true}, true, UpdateMerge},
		{"rebase alone", AllowedMethods{Rebase: true}, true, UpdateRebase},
		{"none allowed", AllowedMethods{}, true, UpdateMerge},
		{"unknown", AllowedMethods{}, false, UpdateCheck},
		{"unknown whatever was kept", AllowedMethods{Rebase: true}, false, UpdateCheck},
	}
	for _, c := range cases {
		if got := BranchUpdate(c.allowed, c.known); got != c.want {
			t.Errorf("%s: BranchUpdate = %q, want %q", c.name, got, c.want)
		}
	}
}
