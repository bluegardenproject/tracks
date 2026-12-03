package cli

import (
	"cmp"
	"context"
	"path/filepath"
	"strconv"

	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/internal/platform"
	"github.com/bluegardenproject/tracks/internal/plugins"
	"github.com/bluegardenproject/tracks/internal/repos"
	"github.com/bluegardenproject/tracks/internal/rpc"
	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/tmux"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/trackwin"
	"github.com/bluegardenproject/tracks/internal/ui/source"
	"github.com/bluegardenproject/tracks/internal/ui/style"
	"github.com/bluegardenproject/tracks/internal/ui/tracksview"
	"github.com/spf13/cobra"
)

// newTracksWindowCmd runs the Tracks window in window 0.
func newTracksWindowCmd(version string) *cobra.Command {
	return &cobra.Command{
		Use:    "tracks-window",
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			paths, err := platform.Resolve()
			if err != nil {
				return err
			}
			command, err := selfCommand()
			if err != nil {
				return err
			}
			t, _ := loadTheme(paths)
			c := tmux.New(paths.TmuxSocket)
			daemon := daemonCalls{tmux: c, paths: paths, version: version}
			var repoSource source.Repos
			var pluginSource source.Plugins
			db, dbErr := store.Open(cmd.Context(), paths.Database)
			if dbErr == nil {
				defer db.Close()
				repoSource = repos.Service{Store: db, Git: repos.Exec{}, Uses: trackUses(daemon)}
				pluginSource = pluginsSource{svc: plugins.Service{Store: db, Dir: paths.Plugins}}
			}
			window := tracksview.New(tracksview.Config{
				Version: version,
				Theme:   t,
				Tracks:  source.Daemon{Station: daemon.station},
				Watch:   daemon.watch,
				Open: func(number int) error {
					return trackwin.Switch(c, sessionName, strconv.Itoa(number), 0)
				},
				End: func(number int) error { return endTrack(cmd.Context(), daemon, c, number) },
				Resume: func(id string, recreate bool, progress func(string)) ([]string, error) {
					return resumeTrack(cmd.Context(), daemon, c, rpc.ResumeParams{ID: id, Recreate: recreate}, progress)
				},
				Promote: func(id string, progress func(string)) error {
					return inPlace(cmd.Context(), daemon, c, func(client rpc.Client) (rpc.CreateResult, error) {
						return client.Promote(cmd.Context(), rpc.PromoteParams{ID: id}, progress)
					})
				},
				Restart: func(id string, progress func(string)) error {
					return inPlace(cmd.Context(), daemon, c, func(client rpc.Client) (rpc.CreateResult, error) {
						return client.Restart(cmd.Context(), rpc.RestartParams{ID: id}, progress)
					})
				},
				Archive: func(id string, force bool) ([]string, error) {
					return archiveTrack(cmd.Context(), daemon, rpc.ArchiveParams{ID: id, Force: force})
				},
				Lost: func(id string) ([]string, error) {
					return derailTrack(cmd.Context(), daemon, rpc.DerailParams{ID: id, Check: true})
				},
				Derail: func(id string, force bool) ([]string, error) {
					return derailTrack(cmd.Context(), daemon, rpc.DerailParams{ID: id, Force: force})
				},
				DismissFailures: func(id string) error {
					return daemon.do(cmd.Context(), func(client rpc.Client) error { return client.DismissFailures(cmd.Context(), id) })
				},
				SetTitle: func(id, title string) error {
					return daemon.do(cmd.Context(), func(client rpc.Client) error { return client.SetTitle(cmd.Context(), id, title) })
				},
				Unarchive: func(id string) error {
					return daemon.do(cmd.Context(), func(client rpc.Client) error { return client.Unarchive(cmd.Context(), id) })
				},
				SetFilter: func(f track.Filter) error {
					return daemon.do(cmd.Context(), func(client rpc.Client) error { return client.SetFilter(cmd.Context(), f) })
				},
				SetUnfolded: func(id string, unfolded bool) error {
					return daemon.do(cmd.Context(), func(client rpc.Client) error { return client.Unfold(cmd.Context(), id, unfolded) })
				},
				FastReview: func(link string, progress func(string)) (name string, err error) {
					err = daemon.do(cmd.Context(), func(client rpc.Client) error {
						r, err := client.FastReview(cmd.Context(), rpc.FastReviewParams{URL: link}, progress)
						name = cmp.Or(r.Title, r.Name)
						return err
					})
					return name, err
				},
				NewTrack:   func() error { return formHere(c, paths, "", false) },
				FastWork:   func() error { return formHere(c, paths, "", true) },
				StartDraft: func(id string) error { return formHere(c, paths, id, false) },
				DiscardDraft: func(id string) error {
					return daemon.do(cmd.Context(), func(client rpc.Client) error { return client.DiscardDraft(cmd.Context(), id) })
				},
				Proxy:         proxySource{daemon},
				Repos:         repoSource,
				ReposErr:      dbErr,
				Plugins:       pluginSource,
				PluginsErr:    dbErr,
				Themes:        themes{c: c, paths: paths, version: version, command: command},
				ThemesDir:     paths.ThemesDir,
				Engines:       engines{path: paths.Settings, mcpDir: filepath.Join(paths.DataDir, "mcp")},
				TrackTypes:    trackTypes{path: paths.Settings},
				Agents:        agentSettings{path: paths.Settings},
				History:       history{path: paths.Settings},
				Notifications: notifications{path: paths.Settings},
				GitHub:        githubSettings{path: paths.Settings},
				About:         about(paths),
			})
			_, err = tea.NewProgram(window,
				tea.WithContext(cmd.Context()),
				tea.WithColorProfile(style.Profile()),
			).Run()
			if cmd.Context().Err() != nil {
				return nil
			}
			return err
		},
	}
}

// about is what Settings shows under About.
func about(paths platform.Paths) [][2]string {
	return [][2]string{
		{"Config folder", paths.ConfigDir},
		{"Settings file", paths.Settings},
		{"Themes folder", paths.ThemesDir},
		{"Data folder", paths.DataDir},
		{"Database", paths.Database},
		{"Worktrees folder", paths.Worktrees},
		{"Daemon log", paths.Log},
		{"tmux socket", paths.TmuxSocket},
	}
}

// endTrack ends the track in window number through the daemon, which
// records it. A window without a track is only closed.
func endTrack(ctx context.Context, daemon daemonCalls, c *tmux.Client, number int) error {
	listed, err := daemon.list(ctx)
	if err != nil {
		return err
	}
	for _, l := range listed {
		if l.Number == number {
			return daemon.do(ctx, func(client rpc.Client) error { return client.End(ctx, l.ID) })
		}
	}
	return c.KillWindow("=" + sessionName + ":" + strconv.Itoa(number))
}

// resumeTrack resumes the ended track through the daemon and switches
// to its window, or returns the worktrees the daemon couldn't find.
func resumeTrack(ctx context.Context, daemon daemonCalls, c *tmux.Client, p rpc.ResumeParams, progress func(string)) ([]string, error) {
	var r rpc.ResumeResult
	err := daemon.do(ctx, func(client rpc.Client) (err error) {
		r, err = client.Resume(ctx, p, progress)
		return err
	})
	if err != nil || len(r.Missing) > 0 {
		return r.Missing, err
	}
	return nil, switchToWindow(c, r.Window)
}

// inPlace runs call, a daemon method that restarts a track's agent,
// and switches to the track's window.
func inPlace(ctx context.Context, daemon daemonCalls, c *tmux.Client, call func(rpc.Client) (rpc.CreateResult, error)) error {
	var r rpc.CreateResult
	err := daemon.do(ctx, func(client rpc.Client) (err error) {
		r, err = call(client)
		return err
	})
	if err != nil {
		return err
	}
	return switchToWindow(c, r.Window)
}

// switchToWindow switches the client to the track window with ID
// window, if it's still there.
func switchToWindow(c *tmux.Client, window string) error {
	infos, err := trackwin.List(c, sessionName)
	if err != nil {
		return err
	}
	for _, in := range infos {
		if in.Window == window {
			return trackwin.Switch(c, sessionName, strconv.Itoa(in.Number), 0)
		}
	}
	return nil
}

func archiveTrack(ctx context.Context, daemon daemonCalls, p rpc.ArchiveParams) (lost []string, err error) {
	err = daemon.do(ctx, func(client rpc.Client) (err error) {
		lost, err = client.Archive(ctx, p)
		return err
	})
	return lost, err
}

func derailTrack(ctx context.Context, daemon daemonCalls, p rpc.DerailParams) (lost []string, err error) {
	err = daemon.do(ctx, func(client rpc.Client) (err error) {
		lost, err = client.Derail(ctx, p)
		return err
	})
	return lost, err
}

// trackUses lists the repos of the open tracks.
func trackUses(daemon daemonCalls) repos.UsesFunc {
	return func(ctx context.Context) ([]repos.Use, error) {
		listed, err := daemon.list(ctx)
		if err != nil {
			return nil, err
		}
		var uses []repos.Use
		for _, l := range listed {
			if !l.Open() {
				continue
			}
			for _, r := range l.Repos {
				if r.RepoID != 0 {
					uses = append(uses, repos.Use{RepoID: r.RepoID, Track: l.Name})
				}
			}
		}
		return uses, nil
	}
}
