package protocol

// Team is one Main Track's delegation ledger. Session IDs identify live PTYs;
// assignment IDs remain stable after their sessions are retired.
type Team struct {
	Main        string       `json:"main"`
	Version     int          `json:"version"`
	Limit       int          `json:"limit"`
	Budget      int          `json:"budget"`
	Assignments []Assignment `json:"assignments,omitempty"`
	History     []PlanChange `json:"history,omitempty"`
	Messages    []RelayEvent `json:"messages,omitempty"`
}

type Brief struct {
	ID        string   `json:"id"`
	Role      string   `json:"role"`
	Objective string   `json:"objective"`
	Criteria  string   `json:"criteria"`
	Needs     []string `json:"needs,omitempty"`
}

type Assignment struct {
	Brief
	State    string `json:"state"`
	Session  string `json:"session,omitempty"`
	Agent    Agent  `json:"agent"`
	Base     string `json:"base,omitempty"`
	Branch   string `json:"branch,omitempty"`
	Revision string `json:"revision,omitempty"`
	Evidence string `json:"evidence,omitempty"`
	Problem  string `json:"problem,omitempty"`
}

type PlanChange struct {
	Version int     `json:"version"`
	Reason  string  `json:"reason"`
	Briefs  []Brief `json:"briefs"`
}

type RelayEvent struct {
	Number  int      `json:"number"`
	From    string   `json:"from"`
	To      string   `json:"to"`
	Kind    string   `json:"kind"`
	Text    string   `json:"text"`
	Options []string `json:"options,omitempty"`
	ReplyTo int      `json:"reply_to,omitempty"`
}

// TeamCommand carries one operation. Core derives the sender from the
// session's private key, never from the message or assignment payload.
type TeamCommand struct {
	Key        string   `json:"key,omitempty"`
	Version    int      `json:"version,omitempty"`
	Reason     string   `json:"reason,omitempty"`
	Briefs     []Brief  `json:"briefs,omitempty"`
	Assignment string   `json:"assignment,omitempty"`
	Revision   string   `json:"revision,omitempty"`
	To         string   `json:"to,omitempty"`
	Kind       string   `json:"kind,omitempty"`
	Text       string   `json:"text,omitempty"`
	Options    []string `json:"options,omitempty"`
	ReplyTo    int      `json:"reply_to,omitempty"`
}
