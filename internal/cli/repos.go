package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/bluegardenproject/tracks/internal/platform"
	"github.com/bluegardenproject/tracks/internal/repos"
	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/spf13/cobra"
)

func newReposCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "repos",
		Short: "list the registered repos: their name, GitHub slug and path",
		Long: "Lists the repos on the Repositories tab, the ones --repo takes. --repo takes a repo's name, " +
			"its GitHub owner/name or its folder's name, in any case, as long as only one repo has it.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			paths, err := platform.Resolve()
			if err != nil {
				return err
			}
			entries, err := listRepos(c.Context(), paths.Database)
			if err != nil {
				return err
			}
			return printRepos(c.OutOrStdout(), entries)
		},
	}
}

// listRepos reads the registered repos from the database at path, which
// it doesn't change. Without a database there are none.
func listRepos(ctx context.Context, path string) ([]repos.Entry, error) {
	db, err := store.OpenReadOnly(ctx, path)
	if errors.Is(err, store.ErrNoDatabase) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer db.Close()
	return repos.Service{Store: db, Git: repos.Exec{}}.List(ctx)
}

// printRepos prints a line per repo.
func printRepos(out io.Writer, entries []repos.Entry) error {
	if len(entries) == 0 {
		_, err := fmt.Fprintln(out, "No repos. The Repositories tab adds them.")
		return err
	}
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tGITHUB\tPATH")
	for _, e := range entries {
		slug := e.Slug()
		if slug == "" {
			slug = "-"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\n", e.Name, slug, e.Path)
	}
	return w.Flush()
}
