package protocol

// Request is one local API call. Every call, including hello, names a version.
type Request struct {
	Version        int               `json:"version"`
	Op             string            `json:"op"`
	ID             string            `json:"id,omitempty"`
	Argv           []string          `json:"argv,omitempty"`
	Dir            string            `json:"dir,omitempty"`
	Name           string            `json:"name,omitempty"`
	Engine         string            `json:"engine,omitempty"`
	Model          string            `json:"model,omitempty"`
	StationID      string            `json:"station_id,omitempty"`
	Digest         string            `json:"digest,omitempty"`
	Git            string            `json:"git,omitempty"`
	PreviousDigest string            `json:"previous_digest,omitempty"`
	Grant          string            `json:"grant,omitempty"`
	CredentialRef  string            `json:"credential_ref,omitempty"`
	Inputs         map[string]string `json:"inputs,omitempty"`
	Step           string            `json:"step,omitempty"`
	Revision       string            `json:"revision,omitempty"`
	Decision       string            `json:"decision,omitempty"`
	Team           *TeamCommand      `json:"team,omitempty"`
	Repository     string            `json:"repository,omitempty"`
	Text           string            `json:"text,omitempty"`
	Cols           int               `json:"cols,omitempty"`
	Rows           int               `json:"rows,omitempty"`
}

type Reply struct {
	Version      int              `json:"version"`
	Error        string           `json:"error,omitempty"`
	Capabilities []string         `json:"capabilities,omitempty"`
	KeptBranch   string           `json:"kept_branch,omitempty"`
	Settings     *Settings        `json:"settings,omitempty"`
	Plugin       *Plugin          `json:"plugin,omitempty"`
	Plugins      []Plugin         `json:"plugins,omitempty"`
	Actions      []WorkflowAction `json:"actions,omitempty"`
	Runs         []Run            `json:"runs,omitempty"`
	Run          *Run             `json:"run,omitempty"`
	Team         *Team            `json:"team,omitempty"`
	StationID    string           `json:"station_id,omitempty"`
	Sessions     []Session        `json:"sessions,omitempty"`
	Session      *Session         `json:"session,omitempty"`
	Terminal     *Terminal        `json:"terminal,omitempty"`
}

type Session struct {
	ID         string `json:"id"`
	StationID  string `json:"station_id,omitempty"`
	State      string `json:"state"`
	ExitCode   *int   `json:"exit_code,omitempty"`
	Track      *Track `json:"track,omitempty"`
	Main       string `json:"main,omitempty"`
	Assignment string `json:"assignment,omitempty"`
	Decisions  int    `json:"decisions,omitempty"`
}

// Track describes the workspace independently of its agent's PTY session.
type Track struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Engine string `json:"engine"`
	Model  string `json:"model,omitempty"`
	Dir    string `json:"dir"`
	Repo   string `json:"repo,omitempty"`
	Branch string `json:"branch,omitempty"`
	Base   string `json:"base,omitempty"`
}

// Terminal is a rendered snapshot, not an output log or a replay of input.
type Terminal struct {
	Screen       string   `json:"screen,omitempty"`
	Scrollback   []string `json:"scrollback,omitempty"`
	Cols         int      `json:"cols,omitempty"`
	Rows         int      `json:"rows,omitempty"`
	CursorX      int      `json:"cursor_x"`
	CursorY      int      `json:"cursor_y"`
	CursorHidden bool     `json:"cursor_hidden"`
	Alternate    bool     `json:"alternate"`
}
