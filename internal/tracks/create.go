package tracks

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/side"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/trackwin"
)

// Created is a new or resumed track and its window.
type Created struct {
	Track  track.Track
	Window trackwin.Window
	// DraftPRs are its repos that open pull requests as drafts by
	// their rule, when it was made.
	DraftPRs []string
	// PR is the existing pull request URL a side track took over, if any.
	PR string
}

// Create makes the track req asks for, as v1 does: check, ID, session,
// worktrees, the engine's command line, the window, and the database
// row last. progress is told each slow step. When a step fails, what
// was made is undone and req is kept as the draft req.Draft; a success
// deletes that draft.
func (s *Service) Create(ctx context.Context, req Request, progress func(string)) (Created, error) {
	if req.Draft == "" {
		req.Draft = NewID(s.now())
	}
	created, err := s.create(ctx, req, progress)
	// The draft is kept or dropped even when ctx is cancelled.
	undo := context.WithoutCancel(ctx)
	if err != nil && req.NoDraft {
		return created, err
	}
	if err != nil {
		if kerr := s.keepDraft(undo, req, err); kerr != nil {
			err = errors.Join(err, kerr)
		}
		return created, err
	}
	_, _ = s.Store.DeleteDraft(undo, req.Draft)
	return created, nil
}

func (s *Service) create(ctx context.Context, req Request, progress func(string)) (Created, error) {
	set, err := s.Settings()
	if err != nil {
		return Created{}, err
	}
	id, model := set.RunsOn(string(req.Kind))
	var pick sideStart
	switch {
	case req.Side:
		if pick, err = pickSideStart(set, req); err != nil {
			return Created{}, err
		}
		id, model = pick.Engine, pick.Model
	case req.Engine != "":
		id, model = req.Engine, req.Model
	}
	engine, ok := s.engine(id)
	info, known := agents.ByID(id)
	switch {
	case id == "":
		return Created{}, ErrNoEngine
	case !ok || !known:
		return Created{}, Problem(fmt.Sprintf("Tracks doesn't know the engine %s.", id))
	case set.Engines.Get(id) == nil && req.Engine != "":
		return Created{}, Problem(fmt.Sprintf("Add %s on the Engines tab, or pick another agent.", info.Name))
	case set.Engines.Get(id) == nil:
		kind := title(req.Kind)
		if req.Side {
			kind = "Side"
		}
		return Created{}, Problem(fmt.Sprintf("Add %s on the Engines tab, or pick another agent for %s tracks in Settings → Tracks.",
			info.Name, kind))
	}
	conf := set.Engines.Get(id)
	if model == "" {
		model = conf.Model
	}

	if req.On != "" && !req.Side {
		return Created{}, Problem("--on stacks side tracks only.")
	}
	if req.PR != "" && !req.Side {
		return Created{}, Problem("--pr takes over a PR in a side track only.")
	}
	if req.PR != "" && req.On != "" {
		return Created{}, Problem("--pr and --on can't be used together.")
	}
	var main track.Track
	if req.Side {
		done, err := s.makingSide(req.Parent)
		if err != nil {
			return Created{}, err
		}
		defer done()
		if main, err = s.sideTrack(ctx, &req); err != nil {
			return Created{}, err
		}
	}
	t, drafts, prefix, err := s.check(ctx, req)
	if err != nil {
		return Created{}, err
	}
	var takenPR *PRFacts
	var takenRepo string
	if req.Side {
		if t.Side, err = s.sideHandle(ctx, t.Parent); err != nil {
			return Created{}, err
		}
		t.ParentName = shown(main)
		if req.On != "" {
			lower, err := s.stackOn(ctx, main, req.On)
			if err != nil {
				return Created{}, err
			}
			if err := s.stack(ctx, &t, lower); err != nil {
				return Created{}, err
			}
		}
		if req.PR != "" {
			takenPR, takenRepo, err = s.takeOverPR(ctx, &t, req.PR)
			if err != nil {
				return Created{}, err
			}
		}
	}
	t.ID, t.Engine, t.Model, t.CreatedAt = s.newID(), id, model, s.now()
	if len(info.Efforts) > 0 {
		t.Effort = set.EffortOn(string(req.Kind), id)
		if req.Side {
			t.Effort = pick.Effort
		}
	}
	name, release, err := s.claimName(t)
	if err != nil {
		return Created{}, err
	}
	defer release()
	t.Name = name
	if prefix != "" {
		t.Title = prefixed(prefix, cmp.Or(t.Title, t.Name))
	}

	if id == agents.Cursor.ID {
		progress("Starting a Cursor chat…")
	}
	if t.Session, err = engine.Session(ctx, info.Program); err != nil {
		return Created{}, err
	}
	if t.Repos, err = s.Worktrees.Add(ctx, t, progress); err != nil {
		return Created{}, err
	}
	s.prepare(ctx, t.Kind, t.Repos)
	// Undoing runs to the end even when ctx is cancelled.
	undo := context.WithoutCancel(ctx)
	removeWorktrees := func() {
		rollback := t
		if takenPR != nil {
			// Don't delete a PR branch on rollback: it may have existed locally before Add.
			repos := make([]track.Repo, len(t.Repos))
			copy(repos, t.Repos)
			for i := range repos {
				if repos[i].Name == takenRepo {
					repos[i].Branch = ""
				}
			}
			rollback.Repos = repos
		}
		_ = s.Worktrees.Remove(undo, rollback)
		s.removeHooks(t.ID)
	}

	setup, err := s.installHooks(t)
	if err != nil {
		removeWorktrees()
		return Created{}, err
	}
	sideSpec := s.sideSpec(ctx, t)
	if takenPR != nil && sideSpec != nil {
		sideSpec.PR = &agents.SidePR{URL: takenPR.URL, Branch: takenPR.Health.HeadBranch, Repo: takenRepo}
	}
	start, err := engine.Command(setup.spec(agents.Spec{
		Track: t, Program: info.Program, Auto: conf.AutoMode(), DraftPRs: drafts, Side: sideSpec,
		SocketDir: s.SocketDir, BinDir: s.BinDir, Setup: s.hasSetup(ctx, t.Repos),
		DevServers: s.hasDevServers(ctx, t.Repos), Checks: s.checkSpec(ctx, t),
	}))
	if err == nil {
		err = start.WritePrompt()
	}
	if err != nil {
		removeWorktrees()
		return Created{}, err
	}

	progress(fmt.Sprintf("Starting %s…", info.Name))
	win, err := s.open(t, info, start)
	if err != nil {
		removeWorktrees()
		return Created{}, err
	}
	if err := s.Store.AddTrack(undo, t); err != nil {
		_ = s.Windows.Close(win.ID)
		removeWorktrees()
		return Created{}, fmt.Errorf("save the track: %w", err)
	}
	// Only now, with the track's row: its agent can't call Tracks' MCP
	// server before its prompt is read.
	if err := s.saveToken(undo, t.ID, setup); err != nil {
		_ = s.Windows.Close(win.ID)
		_ = s.Store.DeleteTrack(undo, t.ID)
		removeWorktrees()
		return Created{}, fmt.Errorf("save the agent's token: %w", err)
	}
	var takenURL string
	if takenPR != nil {
		takenURL = takenPR.URL
		owned := takenPR.PR
		owned.Role = track.PROwn
		owned.CheckedAt = s.now()
		if _, err := s.Store.AddPR(undo, t.ID, owned, owned.CheckedAt); err == nil {
			_, _ = s.Store.SavePRHealth(undo, t.ID, owned.URL, owned.Health)
			_, _, _ = s.Store.SavePRThreads(undo, t.ID, owned.URL, s.waiting(*takenPR))
		}
		// If the main track had the PR attached, detach it (one owner).
		if curMain, err := s.Store.Track(undo, main.ID); err == nil {
			for _, p := range curMain.PRs {
				if p.URL == owned.URL && p.Attached() {
					_, _ = s.Store.DeletePR(undo, main.ID, owned.URL)
					break
				}
			}
		}
	}
	s.sideNotice(undo, t, track.Created)
	if side.Is(t) {
		// What its main track's relay held before it isn't news to it: its
		// first read shows what comes from now on.
		_ = s.Store.MarkRelayCaughtUp(undo, t.Parent, t.Side)
	}
	s.startEager(undo, t)
	return Created{Track: t, Window: win, DraftPRs: drafts, PR: takenURL}, nil
}

// open opens t's window with the agent start runs, and its Platform;
// the daemon's tick opens a Platform that failed. When setting the
// window up fails, it closes it again.
func (s *Service) open(t track.Track, info agents.Engine, start agents.Start) (trackwin.Window, error) {
	win, err := s.Windows.Open(windowSpec(t, info, start))
	if err != nil {
		if win.ID != "" {
			_ = s.Windows.Close(win.ID)
		}
		return trackwin.Window{}, fmt.Errorf("open the window: %w", err)
	}
	_ = s.openPlatform(win.ID, t.ID)
	return win, nil
}

// windowSpec is t's window, with the agent start runs.
func windowSpec(t track.Track, info agents.Engine, start agents.Start) trackwin.Spec {
	terminals := 0
	if t.Terminal {
		terminals = 1
	}
	return trackwin.Spec{
		Track: t.ID, Name: t.Name, Kind: string(t.Kind), Repo: repoNames(t.Repos), Dir: start.Dir,
		Agent: trackwin.Process{Title: info.Name, Command: start.Command}, Terminals: terminals,
	}
}

func repoNames(repos []track.Repo) string {
	names := make([]string, len(repos))
	for i, r := range repos {
		names[i] = r.Name
	}
	return strings.Join(names, ",")
}

// title is k as a type's name: "Work".
func title(k track.Kind) string {
	if k == "" {
		return ""
	}
	return strings.ToUpper(string(k[:1])) + string(k[1:])
}
