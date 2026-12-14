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
// own PR merged before this one did. A branch no PR was merged from
// that is gone keeps its answer, landed.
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
			fmt.Fprintf(&b, "  l%d: repository(owner: %s, name: %s) { pullRequests(headRefName: %s, states: MERGED, first: 5) { nodes { mergedAt } } }\n",
				i, quote(owner), quote(name), quote(f.Health.Base))
		}
		b.WriteString("}\n")
		out, err := g.run(ctx, "", "api", "graphql", "-f", "query="+b.String())
		if errors.Is(err, ErrNoGH) || ctx.Err() != nil {
			return errors.Join(err, ctx.Err())
		}
		var r struct{ Data map[string]json.RawMessage }
		if json.Unmarshal(out, &r) != nil || r.Data == nil {
			errs = append(errs, fmt.Errorf("gh api graphql: no answer on where %d PRs merged to: %w", n, err))
			urls = urls[n:]
			continue
		}
		for i, url := range urls[:n] {
			var repo *struct {
				PullRequests struct {
					Nodes []struct{ MergedAt time.Time }
				}
			}
			if json.Unmarshal(r.Data[fmt.Sprintf("l%d", i)], &repo) != nil || repo == nil {
				errs = append(errs, fmt.Errorf("GitHub didn't say where %s merged to", url))
				continue
			}
			f := a.PRs[url]
			if nodes := repo.PullRequests.Nodes; len(nodes) > 0 {
				f.BaseLanded = false
				for _, m := range nodes {
					if !m.MergedAt.IsZero() && !f.MergedAt.IsZero() && m.MergedAt.Before(f.MergedAt) {
						f.BaseLanded = true
					}
				}
				a.PRs[url] = f
			}
		}
		urls = urls[n:]
	}
	return errors.Join(errs...)
}
