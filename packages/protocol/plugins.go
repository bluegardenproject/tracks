package protocol

// PluginRef identifies an installed declaration and its exact dependency snapshots.
type PluginRef struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Digest  string `json:"digest"`
	Git     string `json:"git,omitempty"`
	Commit  string `json:"commit,omitempty"`
}

// Plugin describes a resolved contract. Permissions are requests, not grants.
type Plugin struct {
	PluginRef
	Requires      map[string]string `json:"requires,omitempty"`
	Contributions []Contribution    `json:"contributions"`
}

type Contribution struct {
	ID          string                  `json:"id"`
	Kind        string                  `json:"kind"`
	Title       string                  `json:"title"`
	Description string                  `json:"description"`
	Category    string                  `json:"category,omitempty"`
	Keywords    []string                `json:"keywords,omitempty"`
	Exposure    string                  `json:"exposure,omitempty"`
	Inputs      map[string]PluginInput  `json:"inputs,omitempty"`
	Outputs     map[string]PluginOutput `json:"outputs,omitempty"`
	Permissions []string                `json:"permissions"`
	Steps       []PluginStep            `json:"steps,omitempty"`
}

type PluginInput struct {
	Type        string   `json:"type"`
	Description string   `json:"description"`
	Optional    bool     `json:"optional,omitempty"`
	Choices     []string `json:"choices,omitempty"`
	Default     string   `json:"default,omitempty"`
}

type PluginOutput struct {
	Type        string `json:"type"`
	Description string `json:"description"`
	From        string `json:"from,omitempty"`
}

type PluginStep struct {
	ID    string            `json:"id"`
	Uses  string            `json:"uses"`
	With  map[string]string `json:"with,omitempty"`
	Needs []string          `json:"needs,omitempty"`
	// When names a required boolean workflow input, as inputs.<key>, that must be true to run an unused leaf.
	When string `json:"when,omitempty"`
	// Retries is the number of extra attempts (0 to 2) for a capability step.
	Retries int `json:"retries,omitempty"`
}
