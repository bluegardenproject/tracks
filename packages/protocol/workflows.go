package protocol

// WorkflowAction is the single-URL form supported by the first execution adapter.
// Grant identifies a specific Station approval, not a credential.
type WorkflowAction struct {
	ID       string `json:"id"`
	Digest   string `json:"digest"`
	Title    string `json:"title"`
	Input    string `json:"input"`
	Label    string `json:"label"`
	Access   string `json:"access"`
	Engine   string `json:"engine"`
	Grant    string `json:"grant,omitempty"`
	Provider string `json:"provider,omitempty"`
}

// Run summaries omit the report. Only get_run returns its contents.
type Run struct {
	ID        string   `json:"id"`
	StationID string   `json:"station_id"`
	Workflow  string   `json:"workflow"`
	Digest    string   `json:"digest"`
	Title     string   `json:"title"`
	Agent     Agent    `json:"agent"`
	Subject   string   `json:"subject"`
	Revision  string   `json:"revision,omitempty"`
	State     string   `json:"state"`
	Steps     []string `json:"steps"`
	Current   int      `json:"current"`
	Started   int64    `json:"started"`
	Report    string   `json:"report,omitempty"`
}
