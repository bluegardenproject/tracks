package tracks

import (
	"slices"

	"github.com/bluegardenproject/tracks/internal/settings"
	"github.com/bluegardenproject/tracks/internal/side"
)

// sideStart is what a side track starts on.
type sideStart struct {
	Engine, Model, Effort string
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

// pickSideStart decides what req's side track starts on: the default, or
// the model req names when Settings allows it.
func pickSideStart(set settings.Settings, req Request) (sideStart, error) {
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
	return start, nil
}
