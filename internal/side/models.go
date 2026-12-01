package side

import (
	"errors"
	"slices"
	"strings"
)

// Model is the engine a side track runs on and its model, "" for the
// engine's own, as `tracks side new --engine --model` names them.
type Model struct {
	Engine string `json:"engine"`
	Model  string `json:"model,omitempty"`
}

// Flags is m as the flags that choose it.
func (m Model) Flags() string {
	if m.Model == "" {
		return "--engine " + m.Engine
	}
	return "--engine " + m.Engine + " --model " + m.Model
}

// Choose is the model a side track starts on: asked, when it's the
// default or one of the allowed ones, and the default when nothing was
// asked. Anything else is refused, naming what's allowed.
func Choose(def Model, allowed []Model, asked *Model) (Model, error) {
	switch {
	case asked == nil:
		return def, nil
	case *asked == def || slices.Contains(allowed, *asked):
		return *asked, nil
	case len(allowed) == 0:
		return Model{}, errors.New("A side track can't run on " + asked.Flags() + ": the user hasn't allowed other models for " +
			"side tracks (Settings → Tracks), so they run on " + def.Flags() + ". Leave out --engine and --model.")
	}
	names := []string{def.Flags() + " (the default)"}
	for _, m := range allowed {
		if m != def {
			names = append(names, m.Flags())
		}
	}
	return Model{}, errors.New("A side track can't run on " + asked.Flags() + ". It may run on " + strings.Join(names, "; ") +
		": `tracks side models` lists them.")
}

// Offered reports whether model is among the listed ones. "" is the
// engine's own, which it always offers; with known false the engine
// can't tell, and the model counts as offered.
func Offered(listed []string, known bool, model string) bool {
	return model == "" || !known || slices.Contains(listed, model)
}

// SwitchedOff is the notice that side track name, @handle, started on
// used, the Work tracks' default, because wanted isn't offered any more.
func SwitchedOff(name, handle string, wanted, used Model) string {
	return "Side track " + name + " (@" + handle + ") started on " + used.Flags() + ", the Work tracks' default: " +
		wanted.Flags() + " isn't offered any more. The user can pick another in Settings → Tracks."
}

// Models is what tracks side models tells the main track's agent: the
// model side tracks run on, and the others it may choose with --engine
// and --model.
func Models(def Model, allowed []Model) string {
	out := "A side track runs on " + def.Flags() + " unless you choose another."
	var others []string
	for _, m := range allowed {
		if m != def {
			others = append(others, "  "+m.Flags())
		}
	}
	if len(others) == 0 {
		return out + "\nThe user hasn't allowed other models for side tracks, so you can't choose one."
	}
	return out + "\nYou may choose:\n" + strings.Join(others, "\n")
}
