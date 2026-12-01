package settings

// SideKind is the key of the side tracks' defaults, beside the track
// types': a side track is a Work track, but it runs on its own default.
const SideKind = "side"

// Tracks are each track type's defaults, by type. A nil one hasn't been
// set, and follows the Engines tab; Side's follows Work's.
type Tracks struct {
	Work   *TrackType `yaml:"work,omitempty"`
	Side   *TrackType `yaml:"side,omitempty"`
	Ask    *TrackType `yaml:"ask,omitempty"`
	Plan   *TrackType `yaml:"plan,omitempty"`
	Review *TrackType `yaml:"review,omitempty"`
	Doc    *TrackType `yaml:"doc,omitempty"`

	// SideModels are the models, besides Side's default, that a main
	// track may start a side track on. None: it can't choose.
	SideModels []SideModel `yaml:"side_models,omitempty"`
}

// SideModel is one model a main track may start side tracks on: an
// engine and a model, "" for the engine's default on the Engines tab.
type SideModel struct {
	Engine string `yaml:"engine"`
	Model  string `yaml:"model,omitempty"`
}

// TrackType is one track type's defaults: the engine its tracks run on,
// which may not be added, the model, "" for the engine's default on the
// Engines tab, and the effort, "" for the engine's own, for an engine
// with effort levels.
type TrackType struct {
	Engine string `yaml:"engine"`
	Model  string `yaml:"model,omitempty"`
	Effort string `yaml:"effort,omitempty"`
}

func (t *Tracks) field(kind string) **TrackType {
	switch kind {
	case "work":
		return &t.Work
	case SideKind:
		return &t.Side
	case "ask":
		return &t.Ask
	case "plan":
		return &t.Plan
	case "review":
		return &t.Review
	case "doc":
		return &t.Doc
	}
	return nil
}

// Get returns kind's defaults, nil when they aren't set.
func (t Tracks) Get(kind string) *TrackType {
	if f := t.field(kind); f != nil {
		return *f
	}
	return nil
}

// Set replaces kind's defaults; nil makes it follow the Engines tab.
func (t *Tracks) Set(kind string, d *TrackType) {
	if f := t.field(kind); f != nil {
		*f = d
	}
}

// RunsOn is what kind's tracks run on: its engine, else Claude when it's
// added, else Cursor; and its model, else that engine's default. The
// engine is "" with none added, and one kind names may not be added.
// The model is "" for the engine's own.
func (s Settings) RunsOn(kind string) (engine, model string) {
	d := s.defaults(kind)
	engine = s.Engines.DefaultID()
	if d != nil {
		engine = d.Engine
	}
	if d != nil && d.Model != "" {
		return engine, d.Model
	}
	if e := s.Engines.Get(engine); e != nil {
		return engine, e.Model
	}
	return engine, ""
}

// defaults are kind's defaults, or Work's for side tracks that have none
// of their own.
func (s Settings) defaults(kind string) *TrackType {
	if d := s.Tracks.Get(kind); d != nil || kind != SideKind {
		return d
	}
	return s.Tracks.Get("work")
}

// ModelOn is the model engine runs when model is "": the engine's
// default on the Engines tab, "" for the CLI's own.
func (s Settings) ModelOn(engine, model string) string {
	if model != "" {
		return model
	}
	if e := s.Engines.Get(engine); e != nil {
		return e.Model
	}
	return ""
}

// EffortOn is the effort kind's tracks start with on engine: kind's own
// when it names that engine, "" for the engine's own.
func (s Settings) EffortOn(kind, engine string) string {
	if d := s.defaults(kind); d != nil && d.Engine == engine {
		return d.Effort
	}
	return ""
}
