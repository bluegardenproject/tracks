package tracks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/bluegardenproject/tracks/internal/track"
)

// readLandings tells, for each PR a that merged into a branch other than
// the repo's default one, whether that branch had landed by then: its
// own PR merged before this one did, and no PR from it is open or merged
// since, as a long-lived branch's promotions are, or the branch is gone
// and no PR was made from it. A PR whose answer couldn't be read isn't
// landed: nothing says it is.
func (g GH) readLandings(ctx context.Context, a Answer) error {
	var urls []string
	for url, f := range a.PRs {
		if f.State == track.PRMerged && f.DefaultBranch != "" && f.Health.Base != "" && f.Health.Base != f.DefaultBranch {
			urls = append(urls, url)
		}
	}
	slices.Sort(urls)
	var errs []error
	for len(urls) > 0 {
		n := min(len(urls), pollChunk)
		var b strings.Builder
		b.WriteString("query {\n")
		for i, url := range urls[:n] {
			f := a.PRs[url]
			owner, name, _ := strings.Cut(f.Repo, "/")
			fmt.Fprintf(&b, "  l%d: repository(owner: %s, name: %s) { pullRequests(headRefName: %s, states: [OPEN, MERGED], first: 10, orderBy: {field: UPDATED_AT, direction: DESC}) { nodes { state mergedAt } } }\n",
				i, quote(owner), quote(name), quote(f.Health.Base))
		}
		b.WriteString("}\n")
		out, err := g.run(ctx, "", "api", "graphql", "-f", "query="+b.String())
		if errors.Is(err, ErrNoGH) || ctx.Err() != nil {
			return errors.Join(err, ctx.Err())
		}
		var r struct {
			Data   map[string]json.RawMessage
			Errors []struct{ Path []any }
		}
		if json.Unmarshal(out, &r) != nil || r.Data == nil {
			errs = append(errs, errors.Join(fmt.Errorf("gh api graphql: no answer on where %d PRs merged to", n), err))
			urls = urls[n:]
			continue
		}
		if err != nil {
			errs = append(errs, err)
		}
		failed := map[string]bool{}
		anywhere := false
		for _, e := range r.Errors {
			alias := ""
			if len(e.Path) > 0 {
				alias, _ = e.Path[0].(string)
			}
			failed[alias] = true
			// An error of no alias may be any one's.
			anywhere = anywhere || alias == ""
		}
		if anywhere {
			errs = append(errs, fmt.Errorf("gh api graphql: an error in the answer says not where"))
			urls = urls[n:]
			continue
		}
		for i, url := range urls[:n] {
			alias := fmt.Sprintf("l%d", i)
			var repo *struct {
				PullRequests struct{ Nodes []madeFrom }
			}
			if failed[alias] || json.Unmarshal(r.Data[alias], &repo) != nil || repo == nil {
				errs = append(errs, fmt.Errorf("GitHub didn't say where %s merged to", url))
				continue
			}
			f := a.PRs[url]
			f.BaseLanded = landed(f.MergedAt, repo.PullRequests.Nodes, f.BaseGone)
			a.PRs[url] = f
		}
		urls = urls[n:]
	}
	return errors.Join(errs...)
}

// madeFrom is a PR made from a branch: its state and when it merged.
type madeFrom struct {
	State    string
	MergedAt time.Time
}

// landed reports whether a PR that merged at mergedAt into a branch went
// nowhere, given the PRs made from that branch, newest first: one merged
// before it, and none open or merged after. With none made from it, a
// branch that's gone (gone) is where it went nowhere.
func landed(mergedAt time.Time, from []madeFrom, gone bool) bool {
	if len(from) == 0 {
		return gone
	}
	before := false
	for _, p := range from {
		switch {
		case p.State == "OPEN":
			return false
		case mergedAt.IsZero() || p.MergedAt.IsZero():
		case p.MergedAt.Before(mergedAt):
			before = true
		default:
			return false
		}
	}
	return before
}
