package tracks

import (
	"context"
	"os/exec"
	"slices"

	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/settings"
	"github.com/bluegardenproject/tracks/internal/side"
)

// sideStart is what a side track starts on.
type sideStart struct {
	Engine, Model, Effort string
	// Off is the model that was chosen but isn't offered any more, when
	// the side track starts on Work's default instead; nil otherwise.
	Off *side.Model
}

// sideModels are what the main track may choose from: the models side
// tracks run on by default, and the others the user allowed, each with
// "" resolved to its engine's default.
func sideModels(set settings.Settings) (def side.Model, allowed []side.Model) {
	engine, model := set.RunsOn(settings.SideKind)
	for _, m := range set.Tracks.SideModels {
		if a := (side.Model{Engine: m.Engine, Model: set.ModelOn(m.Engine, m.Model)}); !slices.Contains(allowed, a) {
			allowed = append(allowed, a)
		}
	}
	return side.Model{Engine: engine, Model: model}, allowed
}

// SideModels are the model side tracks run on by default, and the
// others the main track may choose with --engine and --model.
func (s *Service) SideModels() (def side.Model, allowed []side.Model, err error) {
	set, err := s.Settings()
	if err != nil {
		return def, nil, err
	}
	def, allowed = sideModels(set)
	return def, allowed, nil
}

// sideStart decides what req's side track starts on: the default, or
// the model req names when Settings allows it, and Work's default when
// that model isn't offered any more.
func (s *Service) sideStart(ctx context.Context, set settings.Settings, req Request) (sideStart, error) {
	def, allowed := sideModels(set)
	var asked *side.Model
	if req.Engine != "" {
		asked = &side.Model{Engine: req.Engine, Model: set.ModelOn(req.Engine, req.Model)}
	}
	pick, err := side.Choose(def, allowed, asked)
	if err != nil {
		return sideStart{}, Problem(err.Error())
	}
	start := sideStart{Engine: pick.Engine, Model: pick.Model}
	if pick == def {
		start.Effort = set.EffortOn(settings.SideKind, pick.Engine)
	}
	engine, model := set.RunsOn("work")
	work := side.Model{Engine: engine, Model: model}
	if pick == work || s.offered(ctx, set, pick) {
		return start, nil
	}
	return sideStart{Engine: work.Engine, Model: work.Model, Effort: set.EffortOn("work", work.Engine), Off: &pick}, nil
}

// offered reports whether the engine offers m's model: one the user
// added on the Engines tab, or set as the engine's default, is; else
// one the engine lists, asking the CLI when it lists its own. Claude
// Code can't be asked: Tracks knows only its built-in list. A CLI that
// can't be asked, or an engine that isn't added, leaves the model
// offered: neither says the model is gone, and creating the track
// reports the engine.
func (s *Service) offered(ctx context.Context, set settings.Settings, m side.Model) bool {
	en, known := agents.ByID(m.Engine)
	conf := set.Engines.Get(m.Engine)
	if !known || conf == nil || m.Model == "" || conf.Model == m.Model || slices.Contains(conf.Models, m.Model) {
		return true
	}
	models := en.Models
	var err error
	if en.ListsModels {
		models, err = s.listModels(ctx, en)
	}
	listed := make([]string, len(models))
	for i, model := range models {
		listed[i] = model.ID
	}
	return side.Offered(listed, err == nil, m.Model)
}

func (s *Service) listModels(ctx context.Context, en agents.Engine) ([]agents.Model, error) {
	if s.Models != nil {
		return s.Models(ctx, en)
	}
	path, err := exec.LookPath(en.Program)
	if err != nil {
		return nil, err
	}
	return agents.ListModels(ctx, path)
}
