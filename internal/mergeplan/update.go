package mergeplan

// Update is how an agent brings a PR's branch up to date with its base.
type Update string

const (
	// UpdateMerge merges the base in: a plain push, never a force-push.
	UpdateMerge Update = "merge"
	// UpdateRebase rebases onto the base and force-pushes, for a repo
	// that only allows rebase merges: a merge commit couldn't be merged.
	UpdateRebase Update = "rebase"
	// UpdateCheck is for a repo whose merge methods Tracks hasn't read
	// yet: the agent reads them and follows the same rule.
	UpdateCheck Update = "check"
)

// BranchUpdate is how a branch is updated in a repo that allows the
// merge methods allowed: merging the base in when the repo allows squash
// merges or merge commits, rebasing only when it allows rebase merges
// alone. known is false when Tracks hasn't read them (not polled yet, or
// the API failed), which has the agent check.
func BranchUpdate(allowed AllowedMethods, known bool) Update {
	switch {
	case !known:
		return UpdateCheck
	case allowed.Rebase && !allowed.Squash && !allowed.Merge:
		return UpdateRebase
	}
	return UpdateMerge
}
