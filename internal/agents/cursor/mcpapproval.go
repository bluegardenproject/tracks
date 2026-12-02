package cursor

import "strings"

// DeclineMCPKey is the key that answers Cursor's MCP approval question
// with "Continue without approval".
const DeclineMCPKey = "c"

// mcpApproval are the lines Cursor's MCP approval question shows, in
// the version Tracks knows. All of them together are the question: one
// line alone could be a reply quoting it.
var mcpApproval = []string{
	"MCP Server Approval Required",
	"[a] Approve all servers",
	"[c] Continue without approval",
}

// AsksMCPApproval reports whether screen, a Cursor pane's, shows Cursor
// asking whether to approve the MCP servers a repo configures. The
// reviewer can't go on until someone answers it; it never approves,
// since a server is a command from the repo under review.
func AsksMCPApproval(screen string) bool {
	screen = strings.Join(strings.Fields(screen), " ")
	for _, line := range mcpApproval {
		if !strings.Contains(screen, line) {
			return false
		}
	}
	return true
}
