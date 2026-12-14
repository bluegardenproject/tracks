package tracks

import (
	"context"
	"errors"

	"github.com/bluegardenproject/tracks/internal/git"
	"github.com/bluegardenproject/tracks/internal/repos"
	"github.com/bluegardenproject/tracks/internal/store"
)

// resolveRepo is the repo of all that ref names: its name on the
// Repositories tab, its GitHub owner/name or its folder (see
// repos.Resolve). An ambiguous ref is a Problem listing the candidates;
// one that names nothing is a *repos.NotFoundError.
func resolveRepo(ctx context.Context, all []store.Repo, ref string) (store.Repo, error) {
	r, err := repos.Resolve(all, ref, func(r store.Repo) string {
		origin, err := git.NewPrimaryRepoClient(r.Path).Origin(ctx)
		if err != nil {
			return ""
		}
		return githubRepo(origin)
	})
	var ambiguous *repos.AmbiguousError
	if errors.As(err, &ambiguous) {
		return store.Repo{}, Problem(ambiguous.Error())
	}
	return r, err
}
