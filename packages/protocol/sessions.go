package protocol

// Request is one local API call. Every call, including hello, names a version.
type Request struct {
	Version int      `json:"version"`
	Op      string   `json:"op"`
	ID      string   `json:"id,omitempty"`
	Argv    []string `json:"argv,omitempty"`
	Dir     string   `json:"dir,omitempty"`
	Text    string   `json:"text,omitempty"`
	Cols    int      `json:"cols,omitempty"`
	Rows    int      `json:"rows,omitempty"`
}

type Reply struct {
	Version      int       `json:"version"`
	Error        string    `json:"error,omitempty"`
	Capabilities []string  `json:"capabilities,omitempty"`
	Sessions     []Session `json:"sessions,omitempty"`
	Session      *Session  `json:"session,omitempty"`
	Terminal     *Terminal `json:"terminal,omitempty"`
}

type Session struct {
	ID       string `json:"id"`
	State    string `json:"state"`
	ExitCode *int   `json:"exit_code,omitempty"`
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
