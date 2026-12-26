package protocol

// WorkflowAction describes an inspected action. Input and Label also support
// older single-URL clients and grants. Grant is an approval ID, not a credential.
type WorkflowAction struct {
	ID          string                 `json:"id"`
	Digest      string                 `json:"digest"`
	Title       string                 `json:"title"`
	Input       string                 `json:"input"`
	Label       string                 `json:"label"`
	Access      string                 `json:"access"`
	Engine      string                 `json:"engine"`
	Grant       string                 `json:"grant,omitempty"`
	Provider    string                 `json:"provider,omitempty"`
	Inputs      map[string]PluginInput `json:"inputs,omitempty"`
	Preview     []string               `json:"preview,omitempty"`
	Permissions []string               `json:"permissions,omitempty"`
	Problem     string                 `json:"problem,omitempty"`
}

type Attempt struct {
	Started int64  `json:"started"`
	Ended   int64  `json:"ended,omitempty"`
	State   string `json:"state"`
	Error   string `json:"error,omitempty"`
}

type RunStep struct {
	ID       string    `json:"id"`
	Uses     string    `json:"uses"`
	Needs    []string  `json:"needs,omitempty"`
	Source   string    `json:"source,omitempty"`
	State    string    `json:"state"`
	Subject  string    `json:"subject,omitempty"`
	Revision string    `json:"revision,omitempty"`
	Attempts []Attempt `json:"attempts,omitempty"`
	Outputs  []string  `json:"outputs,omitempty"`
}

// Run summaries omit the report, evidence and result values. Only get_run
// returns those. Progress and Steps have the same order on static runs.
type Run struct {
	ID        string            `json:"id"`
	StationID string            `json:"station_id"`
	Workflow  string            `json:"workflow"`
	Digest    string            `json:"digest"`
	Title     string            `json:"title"`
	Agent     Agent             `json:"agent"`
	Subject   string            `json:"subject"`
	Revision  string            `json:"revision,omitempty"`
	State     string            `json:"state"`
	Steps     []string          `json:"steps"`
	Current   int               `json:"current"`
	Started   int64             `json:"started"`
	Report    string            `json:"report,omitempty"`
	Progress  []RunStep         `json:"progress,omitempty"`
	Evidence  map[string]string `json:"evidence,omitempty"`
	Results   map[string]string `json:"results,omitempty"`
}
