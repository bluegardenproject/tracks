package tracks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bluegardenproject/tracks/internal/actions"
	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/agents/claude"
	"github.com/bluegardenproject/tracks/internal/gitgate"
	"github.com/bluegardenproject/tracks/internal/hooks"
	"github.com/bluegardenproject/tracks/internal/plugin"
	"github.com/bluegardenproject/tracks/internal/plugins"
	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/shellx"
	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/trackwin"
	"github.com/bluegardenproject/tracks/internal/train"
)

// TrainStartRequest starts a plugin train on track ID.
type TrainStartRequest struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Task string `json:"task"`
	// Title names what the train is for; "" for none.
	Title string `json:"title,omitempty"`
	// PR is a pull request link: a checkout of its head, whoever's it is,
	// is what the train's git and reads point at, and it runs in an empty
	// folder. "" works in its track's first repo.
	PR string `json:"pr,omitempty"`
}

// TrainStarted is the train StartTrain started.
type TrainStarted struct {
	Handle string `json:"handle"`
	Kind   string `json:"kind"`
	Engine string `json:"engine"`
}

// TrainKinds builds the registry of available train kinds: the built-in
// reviewer plus every enabled, approved plugin's train components.
// Manifests are read live from each plugin's folder, never cached.
func (s *Service) TrainKinds(ctx context.Context) (train.Registry, error) {
	installed, err := s.Store.Plugins(ctx)
	if err != nil {
		return train.Registry{}, err
	}
	var extra []train.Kind
	for _, p := range installed {
		if !p.Enabled {
			continue
		}
		m, _, err := plugin.Load(p.Dir)
		if err != nil {
			continue
		}
		var approved plugin.Approval
		if err := json.Unmarshal([]byte(p.Approved), &approved); err != nil {
			continue
		}
		if !approved.Equal(plugin.ApprovalOf(m)) {
			continue
		}
		extra = append(extra, train.KindsFromPlugin(p.Dir, m)...)
	}
	return train.NewRegistry(extra...), nil
}

// lookupPluginTrain reads the plugin's manifest and stored settings live,
// checks it is enabled and still matches its approval, and returns the
// named train kind and its stored settings.
func (s *Service) lookupPluginTrain(ctx context.Context, kindName string) (train.Kind, map[string]any, error) {
	if kindName == string(train.Reviewer) {
		return train.Kind{}, nil, Problem("Start a reviewer with tracks review.")
	}
	pluginName, compName, ok := train.ParseKindName(kindName)
	if !ok {
		return train.Kind{}, nil, Problem(fmt.Sprintf("%q isn't a train kind; use <plugin>/<train>.", kindName))
	}
	p, err := s.Store.Plugin(ctx, pluginName)
	if errors.Is(err, store.ErrNotFound) {
		return train.Kind{}, nil, Problem(fmt.Sprintf("No plugin called %s is installed.", pluginName))
	}
	if err != nil {
		return train.Kind{}, nil, err
	}
	if !p.Enabled {
		return train.Kind{}, nil, Problem(fmt.Sprintf("Plugin %s is disabled; enable it before starting its trains.", pluginName))
	}
	m, _, err := plugin.Load(p.Dir)
	if err != nil {
		return train.Kind{}, nil, Problem(fmt.Sprintf("Plugin %s's manifest can't be loaded: %v", pluginName, err))
	}
	var approved plugin.Approval
	if err := json.Unmarshal([]byte(p.Approved), &approved); err != nil {
		return train.Kind{}, nil, fmt.Errorf("%s's approval: %w", pluginName, err)
	}
	if !approved.Equal(plugin.ApprovalOf(m)) {
		return train.Kind{}, nil, Problem(fmt.Sprintf("%s's manifest changed since it was approved; run tracks plugin update %s.", pluginName, pluginName))
	}
	stored, err := plugins.DecodeSettings(p.Settings)
	if err != nil {
		return train.Kind{}, nil, fmt.Errorf("%s's settings: %w", pluginName, err)
	}
	for _, k := range train.KindsFromPlugin(p.Dir, m) {
		if k.Component == compName {
			return k, stored, nil
		}
	}
	return train.Kind{}, nil, Problem(fmt.Sprintf("Plugin %s has no train called %s.", pluginName, compName))
}

// StartTrain starts an instance of req.Kind on track req.ID.
func (s *Service) StartTrain(ctx context.Context, req TrainStartRequest) (TrainStarted, error) {
	if s.Reviewers == nil || s.HooksDir == "" {
		return TrainStarted{}, errors.New("trains need tmux and a hooks folder")
	}
	t, err := s.Store.Track(ctx, req.ID)
	if errors.Is(err, store.ErrNotFound) {
		return TrainStarted{}, Problem("That track is gone.")
	} else if err != nil {
		return TrainStarted{}, err
	}
	if !t.Open() {
		return TrainStarted{}, Problem(t.Name + " isn't open.")
	}
	if strings.TrimSpace(req.Task) == "" {
		return TrainStarted{}, Problem("A train needs a task.")
	}
	title := strings.TrimSpace(req.Title)
	if err := train.CheckTitle(title); err != nil {
		return TrainStarted{}, Problem(err.Error() + ".")
	}
	kind, stored, err := s.lookupPluginTrain(ctx, req.Kind)
	if err != nil {
		return TrainStarted{}, err
	}
	engineID, model := kind.ResolveEngine(t.Engine)
	if engineID != agents.Claude.ID {
		return TrainStarted{}, Problem(fmt.Sprintf("Plugin trains run on Claude Code only for now; %s asked for %s.", kind.Name, engineID))
	}
	if kind.Permissions != "read" {
		return TrainStarted{}, Problem(fmt.Sprintf("Plugin trains only support permissions: read for now (%s declares %s).", kind.Name, kind.Permissions))
	}
	e, ok := agents.ByID(engineID)
	if !ok {
		return TrainStarted{}, Problem(fmt.Sprintf("Tracks doesn't know the engine %q.", engineID))
	}
	servers, err := s.listMCP(ctx, e.Program)
	if err != nil {
		return TrainStarted{}, fmt.Errorf("check %s's MCP servers: %w", e.Name, err)
	}
	allowedMCP, disallowedMCP, err := claude.ResolveMCP(plugin.Servers(kind.RequiresMCP), servers)
	if err != nil {
		return TrainStarted{}, Problem(err.Error() + ".")
	}
	var pr *trainPR
	if link := strings.TrimSpace(req.PR); link != "" {
		resolved, err := s.resolveTrainPR(ctx, link)
		if err != nil {
			return TrainStarted{}, err
		}
		pr = &resolved
	}
	var realGH string
	if kind.Git != "" || strings.TrimSpace(req.PR) != "" {
		if err := s.checkGitVersion(ctx); err != nil {
			return TrainStarted{}, err
		}
		if kind.Git == gitgate.PR {
			if realGH, err = ghPath(); err != nil {
				return TrainStarted{}, err
			}
		}
	}
	workdir := trainWorkdir(t)
	resolvedPluginDir, err := filepath.EvalSymlinks(kind.Dir)
	if err != nil {
		return TrainStarted{}, Problem(fmt.Sprintf("Plugin %s's folder can't be read: %v", kind.Plugin, err))
	}
	briefPath := filepath.Join(resolvedPluginDir, filepath.FromSlash(kind.Brief))
	readRules, err := claude.ReadRules(resolvedPluginDir, kind.Dir)
	if err != nil {
		return TrainStarted{}, Problem(fmt.Sprintf("Plugin %s's folder can't be read by a train: %v.", kind.Plugin, err))
	}

	var gitPolicy *gitgate.Policy
	if kind.Git != "" {
		gitPolicy = &gitgate.Policy{Level: kind.Git, Repos: gitRepos(ctx, t, pr)}
	}

	s.reviewMu.Lock()
	defer s.reviewMu.Unlock()
	handle, err := s.newTitledHandle(ctx, t.ID, kind.Prefix(), title)
	if err != nil {
		return TrainStarted{}, err
	}
	rec := store.TrainRecord{Track: t.ID, Handle: handle, Kind: kind.Name, Title: title, DisplayName: kind.Display, At: s.now()}
	if err := s.Store.AddTrain(ctx, rec); err != nil {
		return TrainStarted{}, err
	}
	dir := s.trainDir(t.ID, handle)
	if gitPolicy != nil && gitPolicy.Level == gitgate.PR {
		gitPolicy.GH = filepath.Join(dir, "bin", "gh")
	}
	opened := false
	defer func() {
		if !opened {
			_ = s.Store.DropTrain(context.WithoutCancel(ctx), t.ID, handle)
			_ = s.Store.DropTrainToken(context.WithoutCancel(ctx), t.ID, handle)
			_ = s.removeTrainFolder(ctx, dir)
		}
	}()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return TrainStarted{}, err
	}
	var code *gitgate.Checkout
	if pr != nil {
		// The fetches go to the network: the handle is reserved, so the
		// lock the reviewers' replies wait on is let go meanwhile.
		s.reviewMu.Unlock()
		codeDir, err := s.addTrainCode(ctx, dir, *pr, nil)
		s.reviewMu.Lock()
		if err != nil {
			return TrainStarted{}, err
		}
		if cur, err := s.Store.Track(ctx, t.ID); err != nil || !cur.Open() {
			return TrainStarted{}, Problem(t.Name + " ended while its pull request was fetched.")
		}
		if code, err = prCheckoutEnv(codeDir); err != nil {
			return TrainStarted{}, err
		}
		// Not the track's repo, whose files (a copied .env) a pull
		// request's text could talk the train into reading: a folder
		// that is always empty, the same one for every such train, so
		// Claude Code's trust question is asked once.
		if workdir, err = s.emptyCwd(); err != nil {
			return TrainStarted{}, err
		}
		codeRules, err := codeReadRules(codeDir)
		if err != nil {
			return TrainStarted{}, err
		}
		readRules = append(readRules, codeRules...)
	}
	run := newRun()
	token := agents.NewToken()
	if err := s.Store.SetTrainToken(ctx, t.ID, handle, agents.HashToken(token)); err != nil {
		return TrainStarted{}, err
	}
	for name, text := range map[string]string{"agent": kind.Name, "run": run} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			return TrainStarted{}, err
		}
	}
	tracksBin := filepath.Join(s.BinDir, "tracks")
	var sends []string
	if kind.Relay != nil {
		sends = slices.Clone(kind.Relay.Sends)
	}
	sess := reviewSession{
		Engine:     engineID,
		Program:    e.Program,
		Model:      model,
		Workspace:  workdir,
		Tracks:     tracksBin,
		Lifecycle:  kind.Lifecycle,
		ReadsRelay: kind.ReadsRelay(),
		Sends:      sends,
	}
	if err := sess.save(dir); err != nil {
		return TrainStarted{}, err
	}
	settingsFile, mcpFile, err := hooks.InstallTrain(filepath.Join(dir, "hooks"), engineID, "", s.Socket, tracksBin, &hooks.MCPGate{Allow: allowedMCP, Requires: plugin.Servers(kind.RequiresMCP), Limits: claude.MCPToolLimits(plugin.ToolLimits(kind.RequiresMCP), servers)}, readRules, gitPolicy)
	if err != nil {
		return TrainStarted{}, err
	}
	prompt := pluginTrainPrompt(req.Task, resolvedPluginDir, kind.Settings, stored)
	if pr != nil {
		prompt += "\n\n" + trainPRPrompt(*pr, code.WorkTree, kind.Git)
	}
	promptFile := filepath.Join(dir, "prompt.md")
	if err := agents.WritePrompt(promptFile, prompt); err != nil {
		return TrainStarted{}, err
	}
	script := string(claude.TrainLine(e.Program, model, settingsFile, mcpFile, briefPath, promptFile, kind.Permissions, gitPolicy != nil, disallowedMCP))
	if gitPolicy != nil {
		wrapper := ""
		if gitPolicy.Level == gitgate.PR {
			if wrapper, err = writeGHWrapper(dir, realGH, code); err != nil {
				return TrainStarted{}, err
			}
		}
		script = gitgate.Prelude(code, wrapper) + script
	}
	name := e.Name
	if model != "" {
		name += " (" + model + ")"
	}
	spec := trackwin.TrainSpec{
		Track:   t.ID,
		Handle:  handle,
		Role:    trackwin.RoleTrain,
		Dir:     workdir,
		Process: trackwin.Process{Title: kind.Name + ": " + name, Command: s.trainCommand(t.ID, handle, token, script)},
		Header:  actions.TrainHeader(handle, kind.Name, trackwin.TrainBadgeOption),
	}
	if err := s.Reviewers.OpenReviewer(spec); err != nil {
		return TrainStarted{}, err
	}
	opened = true
	s.showBadge(trackwin.TrainSession(t.ID, handle), actions.Badges(track.Active))
	if err := os.WriteFile(filepath.Join(dir, "handle"), []byte(handle), 0o600); err != nil {
		return TrainStarted{}, err
	}
	if err := s.notice(context.WithoutCancel(ctx), t.ID, "@"+handle+" joined: "+kind.Name+" on "+name+"."); err != nil {
		return TrainStarted{}, err
	}
	if s.Changes != nil {
		s.Changes.Notify()
	}
	return TrainStarted{Handle: handle, Kind: kind.Name, Engine: name}, nil
}

func (s *Service) listMCP(ctx context.Context, program string) ([]agents.MCPServer, error) {
	if s.ListMCP != nil {
		return s.ListMCP(ctx, program)
	}
	return agents.ListMCP(ctx, program, filepath.Join(s.HooksDir, "mcp-probe"))
}

func trainWorkdir(t track.Track) string {
	for _, r := range t.Repos {
		if d := r.Dir(); d != "" {
			return d
		}
	}
	return agents.Home()
}

// pluginTrainPrompt builds the prompt sent to a plugin train: the task,
// the plugin's effective settings (stored values over defaults) as data,
// where its plugin's files are, and how to report back.
func pluginTrainPrompt(task, pluginDir string, settings []plugin.Setting, stored map[string]any) string {
	var b strings.Builder
	b.WriteString(strings.TrimSpace(task))
	if len(settings) > 0 {
		resolved := plugin.ResolveSettings(settings, stored)
		b.WriteString("\n\nPlugin settings (data):\n")
		for _, st := range settings {
			fmt.Fprintf(&b, "%s: %s\n", st.Name, plugin.FormatSetting(resolved[st.Name]))
		}
	}
	fmt.Fprintf(&b, "\n\nYour plugin's files are in %s; your brief says which to read.", pluginDir)
	b.WriteString("\n\nWhen finished, send your report to track using the relay_send tool (to: \"track\", kind: \"report\"). After your report, stay: the track may send you follow-ups on the relay; answer each with a new report.")
	return b.String()
}

// trainCommand runs script in a plugin train's pane with its track ID,
// handle, agent token, socket dir and Tracks on PATH.
func (s *Service) trainCommand(id, handle, token, script string) string {
	env := "TRACKS_ID=" + shellx.Quote(id) +
		" TRACKS_SOCKET_DIR=" + shellx.Quote(s.SocketDir) +
		" " + agents.TokenEnv + "=" + shellx.Quote(token) +
		" TRACKS_TRAIN=" + shellx.Quote(handle)
	if s.BinDir != "" {
		env += " PATH=" + shellx.Quote(s.BinDir) + `:"$PATH"`
	}
	return env + " sh -c " + shellx.Quote(script)
}

// TrainRelaySend sends a message from train handle on track id's relay,
// enforcing the manifest's relay.sends and the star rule. When a
// one-shot train sends a report, its report is recorded so its status
// transitions to done (as the reviewer does).
func (s *Service) TrainRelaySend(ctx context.Context, id, handle, to string, kind relay.Kind, body string, f relay.Fields) (relay.Message, error) {
	t, err := s.relayTrack(ctx, id)
	if err != nil {
		return relay.Message{}, err
	}
	outcome, refs, err := f.Resolve(prRepo(t))
	if err != nil {
		return relay.Message{}, Problem(err.Error() + ".")
	}
	switch {
	case f.ReplyTo < 0:
		return relay.Message{}, Problem(fmt.Sprintf("%d isn't a message's number.", f.ReplyTo))
	case f.ReplyTo != 0 && kind != relay.Answer:
		return relay.Message{}, Problem(relay.ErrNotAnswer.Error() + ".")
	}
	to = strings.TrimPrefix(to, "@")
	if err := relay.CheckSend(handle, to, kind, body); err != nil {
		return relay.Message{}, Problem(err.Error() + ".")
	}
	dir := s.trainDir(id, handle)
	sess, err := loadSession(dir)
	if err != nil {
		return relay.Message{}, Problem(fmt.Sprintf("Train @%s isn't running.", handle))
	}
	if !slices.Contains(sess.Sends, string(kind)) {
		return relay.Message{}, Problem(fmt.Sprintf("@%s isn't allowed to send %s messages.", handle, kind))
	}
	draft := relay.Message{From: handle, To: to, Kind: kind, Body: body, Outcome: outcome, Refs: refs, ReplyTo: f.ReplyTo, At: s.now()}
	m, err := s.addMessage(ctx, id, draft)
	if err != nil {
		return relay.Message{}, err
	}
	if s.Notify != nil {
		s.notify(trainNotice(id, t.Name, m))
	}
	if kind == relay.Report && sess.Lifecycle == "one-shot" {
		s.reviewMu.Lock()
		_ = writeWhole(filepath.Join(dir, "report.md"), body)
		outcomePath := filepath.Join(dir, "report.outcome")
		if outcome != "" {
			_ = writeWhole(outcomePath, string(outcome))
		} else {
			_ = os.Remove(outcomePath)
		}
		s.reviewMu.Unlock()
		if s.Changes != nil {
			s.Changes.Notify()
		}
	}
	return m, nil
}

// TrainRelayRead reads unread messages for train handle on track id's
// relay, checking that its manifest allows reading.
func (s *Service) TrainRelayRead(ctx context.Context, id, handle string) ([]relay.Message, error) {
	sess, err := loadSession(s.trainDir(id, handle))
	if err != nil {
		return nil, Problem(fmt.Sprintf("Train @%s isn't running.", handle))
	}
	if !sess.ReadsRelay {
		return nil, Problem(fmt.Sprintf("@%s isn't allowed to read the relay.", handle))
	}
	return s.RelayRead(ctx, id, handle)
}

// TrainRelayWait waits for messages for train handle on track id's
// relay, checking that its manifest allows reading.
func (s *Service) TrainRelayWait(ctx context.Context, id, handle string) ([]relay.Message, error) {
	sess, err := loadSession(s.trainDir(id, handle))
	if err != nil {
		return nil, Problem(fmt.Sprintf("Train @%s isn't running.", handle))
	}
	if !sess.ReadsRelay {
		return nil, Problem(fmt.Sprintf("@%s isn't allowed to read the relay.", handle))
	}
	return s.RelayWait(ctx, id, handle)
}
