package protocol

const DefaultStation = "default"

// Settings is the profile snapshot returned alongside the session list.
type Settings struct {
	Stations     []Station   `json:"stations"`
	Plugins      []PluginRef `json:"plugins,omitempty"`
	Repositories []string    `json:"repositories"`
	Agent        Agent       `json:"agent"`
}

type Agent struct {
	Engine string `json:"engine"`
	Model  string `json:"model,omitempty"`
}

type Station struct {
	ID           string           `json:"id"`
	Name         string           `json:"name"`
	Plugins      []string         `json:"plugins,omitempty"`
	Actions      []WorkflowAction `json:"actions,omitempty"`
	Repositories []string         `json:"repositories"`
	Agent        Agent            `json:"agent"`
	Inherited    bool             `json:"inherited"`
}

func (s *Settings) Station(id string) (Station, bool) {
	if id == "" {
		id = DefaultStation
	}
	if s != nil {
		for _, station := range s.Stations {
			if station.ID == id {
				return station, true
			}
		}
	}
	return Station{}, false
}
