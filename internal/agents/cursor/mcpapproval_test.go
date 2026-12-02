package cursor

import "testing"

func TestAsksMCPApproval(t *testing.T) {
	screen := `
  ╭─────────────────────────────╮
  │  ⚠ MCP Server Approval Required
  │  The following MCP servers need to be approved:
  │    • playwright-desktop (command: npx)
  │    [a] Approve all servers
  │    [c] Continue without approval
  │    [q] Quit
  ╰─────────────────────────────╯`
	if !AsksMCPApproval(screen) {
		t.Error("the approval question wasn't seen")
	}
	if AsksMCPApproval("The repo asks for MCP Server Approval Required in its docs.") ||
		AsksMCPApproval("Press [c] Continue without approval to go on, or [a] Approve all servers.") {
		t.Error("a reviewer's own words were taken for the question")
	}
}
