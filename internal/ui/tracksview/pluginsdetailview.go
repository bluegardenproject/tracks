package tracksview

import (
	"fmt"
	"strings"

	"github.com/bluegardenproject/tracks/internal/plugin"
	"github.com/bluegardenproject/tracks/internal/plugins"
	"github.com/bluegardenproject/tracks/internal/theme"
	"github.com/bluegardenproject/tracks/internal/ui/source"
	"github.com/bluegardenproject/tracks/internal/ui/widget"
)

func (m Model) pluginDetailBody(width, height int) ([]string, []pluginHit) {
	p := m.plugins
	switch {
	case p.pendingAdd != nil:
		return m.pluginApproveAddBody(width)
	case p.pendingUpdate != nil:
		return m.pluginApproveUpdateBody(width)
	case p.selected < 0 || p.selected >= len(p.entries):
		return m.pluginAddFormBody(width)
	default:
		return m.pluginEntryBody(p.entries[p.selected], width, height)
	}
}

func (m Model) pluginAddFormBody(width int) ([]string, []pluginHit) {
	f := m.plugins.form
	var lines []string
	var hits []pluginHit

	bracket := theme.BorderDefault
	switch {
	case f.addErr != "":
		bracket = theme.StateDangerText
	case m.plugins.editing && f.focus == pctlSource:
		bracket = theme.BorderFocus
	}
	lines = append(lines, m.fg(theme.TextDefault).Render("Source"))
	lines = append(lines, m.wrap(theme.TextMuted, "Git URL (url[@ref], with --path <folder> for a subfolder), a GitHub tree URL, or a local folder (~/…, ./…, /…).", width)...)
	hits = append(hits, pluginHit{pctlSource, len(lines), 0, width})
	lines = append(lines, widget.Input(m.palette, f.addInput, max(4, width-2), bracket))
	if f.addErr != "" {
		lines = append(lines, m.wrap(theme.StateDangerText, f.addErr, width)...)
	}
	lines = append(lines, "")
	if m.plugins.busy {
		lines = append(lines, m.fg(theme.TextMuted).Render("Fetching plugin…"))
		return lines, hits
	}
	lines, hits = m.pluginButtons(lines, hits, []pluginButton{{pctlAdd, "Add", widget.ButtonDefault}})
	return lines, hits
}

func (m Model) pluginApproveAddBody(width int) ([]string, []pluginHit) {
	prop := m.plugins.pendingAdd.Proposal
	var lines []string
	var hits []pluginHit

	if prop.Source.Local != "" {
		lines = append(lines, m.wrap(theme.TextDefault,
			fmt.Sprintf("Linked from %s: not pinned, its code runs as it is on disk.", shortenHome(prop.Source.Local)), width)...)
	} else {
		src := prop.Source.String()
		lines = append(lines, m.wrap(theme.TextDefault,
			fmt.Sprintf("From %s at %s.", src, shortCommit(prop.Commit)), width)...)
	}
	for _, w := range prop.Warnings {
		lines = append(lines, m.wrap(theme.StateWarningText, "Warning: "+w, width)...)
	}
	lines = append(lines, "")
	lines = append(lines, m.approvalLines(prop.Approval, width)...)
	lines = append(lines, "")
	lines, hits = m.pluginButtons(lines, hits, []pluginButton{
		{pctlApprove, "Approve", widget.ButtonDefault},
		{pctlDecline, "Decline", widget.ButtonDefault},
	})
	return lines, hits
}

func (m Model) pluginApproveUpdateBody(width int) ([]string, []pluginHit) {
	ch := m.plugins.pendingUpdate.Change
	var lines []string
	var hits []pluginHit

	if ch.Local {
		lines = append(lines, m.wrap(theme.TextDefault, ch.Name+": its plugin.yaml asks for something else now.", width)...)
	} else {
		lines = append(lines, m.wrap(theme.TextDefault, fmt.Sprintf("%s: %s → %s", ch.Name, shortCommit(ch.From), shortCommit(ch.To)), width)...)
	}
	for _, w := range ch.Warnings {
		lines = append(lines, m.wrap(theme.StateWarningText, "Warning: "+w, width)...)
	}
	if ch.ManifestDiff != "" {
		lines = append(lines, "", m.fg(theme.TextDefault).Bold(true).Render("plugin.yaml"))
		for _, dl := range strings.Split(strings.TrimRight(ch.ManifestDiff, "\n"), "\n") {
			tok := theme.TextMuted
			switch {
			case strings.HasPrefix(dl, "+") && !strings.HasPrefix(dl, "+++"):
				tok = theme.StateSuccessText
			case strings.HasPrefix(dl, "-") && !strings.HasPrefix(dl, "---"):
				tok = theme.StateDangerText
			}
			lines = append(lines, m.wrap(tok, dl, width)...)
		}
	}
	if ch.Unknown {
		lines = append(lines, "")
		lines = append(lines, m.wrap(theme.StateWarningText, "The installed commit can't be compared: treat every file as changed.", width)...)
	}
	if len(ch.Code) > 0 {
		lines = append(lines, "", m.fg(theme.TextDefault).Bold(true).Render("Code and other files changed"))
		for _, f := range ch.Code {
			lines = append(lines, m.wrap(theme.TextMuted, "  "+f, width)...)
		}
	}
	if len(ch.Widens) > 0 {
		lines = append(lines, "", m.fg(theme.StateWarningText).Bold(true).Render("It now asks for more"))
		for _, w := range ch.Widens {
			lines = append(lines, m.wrap(theme.StateWarningText, "  "+w, width)...)
		}
	}
	lines = append(lines, "")
	lines = append(lines, m.approvalLines(ch.Approval, width)...)
	lines = append(lines, "")
	lines, hits = m.pluginButtons(lines, hits, []pluginButton{
		{pctlApprove, "Approve update", widget.ButtonDefault},
		{pctlDecline, "Decline", widget.ButtonDefault},
	})
	return lines, hits
}

func (m Model) approvalLines(a plugin.Approval, width int) []string {
	var lines []string
	for _, raw := range strings.Split(strings.TrimRight(a.Describe(), "\n"), "\n") {
		tok := theme.TextMuted
		switch {
		case raw == "Components:" || strings.HasPrefix(raw, "Runs code"):
			lines = append(lines, m.fg(theme.TextDefault).Bold(true).Render(raw))
			continue
		case strings.HasPrefix(raw, "  ") && !strings.HasPrefix(raw, "    "):
			tok = theme.TextDefault
		}
		lines = append(lines, m.wrap(tok, raw, width)...)
	}
	return lines
}

func (m Model) pluginEntryBody(e source.PluginEntry, width, height int) ([]string, []pluginHit) {
	var lines []string
	var hits []pluginHit

	statusTok, statusWord := theme.StateSuccessText, "enabled"
	if !e.Enabled {
		statusTok, statusWord = theme.TextFaint, "disabled"
	}
	lines = append(lines, m.fg(theme.TextDefault).Bold(true).Render(e.Name)+"  "+m.fg(statusTok).Render(statusWord))
	if e.Local {
		lines = append(lines, m.wrap(theme.TextMuted, "Local: "+shortenHome(e.Source)+" (not pinned)", width)...)
	} else {
		src := plugins.Source{URL: e.Source, Ref: e.Ref, Path: e.Subdir()}.String()
		lines = append(lines, m.wrap(theme.TextMuted, fmt.Sprintf("%s  (%s)", src, shortCommit(e.Pinned)), width)...)
	}
	if e.LoadErr != nil {
		lines = append(lines, m.wrap(theme.StateDangerText, e.LoadErr.Error(), width)...)
	}

	if req := requiredMCPs(e); len(req) > 0 {
		missing, checked, checking, errs := m.missingMCPs(e)
		switch {
		case len(missing) > 0:
			lines = append(lines, "")
			for _, miss := range missing {
				lines = append(lines, m.wrap(theme.StateWarningText,
					fmt.Sprintf("⚠ Missing MCP server %s for %s", miss.server, strings.Join(miss.engines, ", ")), width)...)
			}
		case checking:
			lines = append(lines, "", m.fg(theme.TextMuted).Render("Checking required MCP servers…"))
		case len(errs) > 0:
			lines = append(lines, "")
			for _, errStr := range errs {
				lines = append(lines, m.wrap(theme.StateWarningText, "Couldn't check MCP servers ("+errStr+")", width)...)
			}
		case checked:
			lines = append(lines, "", m.fg(theme.StateSuccessText).Render("Required MCP servers available: "+strings.Join(req, ", ")))
		}
	}

	lines = append(lines, "")
	toggleLabel := "Disable"
	if !e.Enabled {
		toggleLabel = "Enable"
	}
	lines, hits = m.pluginButtons(lines, hits, []pluginButton{
		{pctlUpdate, "Update", widget.ButtonDefault},
		{pctlToggle, toggleLabel, widget.ButtonDefault},
		{pctlRemove, "Remove", widget.ButtonDanger},
	})

	lines = append(lines, "")
	lines = append(lines, m.approvalLines(e.Approval, width)...)

	f := m.plugins.form
	if len(f.settings) > 0 {
		lines = append(lines, "", m.fg(theme.TextDefault).Bold(true).Render("Settings"))
		for i, sf := range f.settings {
			ctl := pctlSetting + pluginControl(i)
			focused := m.plugins.editing && f.focus == ctl
			switch {
			case sf.schema.Type == "bool":
				box := "[ ]"
				if sf.boolVal {
					box = "[x]"
				}
				boxColor := theme.BorderDefault
				if focused {
					boxColor = theme.BorderFocus
				}
				hits = append(hits, pluginHit{ctl, len(lines), 0, width})
				lines = append(lines, m.fg(boxColor).Render(box)+" "+m.fg(theme.TextDefault).Render(sf.schema.Name))
			case sf.isEnum():
				bracket := theme.BorderDefault
				if focused {
					bracket = theme.BorderFocus
				}
				val := sf.schema.Values[sf.valueIdx]
				hits = append(hits, pluginHit{ctl, len(lines), 0, width})
				lines = append(lines, m.fg(theme.TextDefault).Render(sf.schema.Name)+"  "+
					m.fg(bracket).Render("[ "+val+" ]")+"  "+
					m.fg(theme.TextFaint).Render("("+strings.Join(sf.schema.Values, " | ")+")"))
			default:
				bracket := theme.BorderDefault
				switch {
				case sf.err != "":
					bracket = theme.StateDangerText
				case focused:
					bracket = theme.BorderFocus
				}
				label := sf.schema.Name
				if sf.schema.Type == "int" {
					label += " (int)"
				}
				lines = append(lines, m.fg(theme.TextDefault).Render(label))
				hits = append(hits, pluginHit{ctl, len(lines), 0, width})
				lines = append(lines, widget.Input(m.palette, sf.input, max(4, width-2), bracket))
			}
			if d := sf.schema.Description; d != "" {
				lines = append(lines, m.wrap(theme.TextMuted, d, width)...)
			}
			if sf.err != "" {
				lines = append(lines, m.wrap(theme.StateDangerText, sf.err, width)...)
			}
		}
		lines = append(lines, "")
		switch {
		case m.plugins.leaving != nil:
			lines = append(lines, m.fg(theme.StateWarningText).Render("Unsaved settings."))
			lines, hits = m.pluginButtons(lines, hits, []pluginButton{
				{pctlPromptSave, "Save", widget.ButtonDefault},
				{pctlPromptDiscard, "Discard", widget.ButtonDefault},
				{pctlPromptCancel, "Cancel", widget.ButtonDefault},
			})
		case f.dirty():
			lines, hits = m.pluginButtons(lines, hits, []pluginButton{{pctlSaveSettings, "Save settings", widget.ButtonDefault}})
		}
	}

	_ = height
	return lines, hits
}

type pluginButton struct {
	control pluginControl
	label   string
	kind    widget.ButtonKind
}

func (m Model) pluginButtons(lines []string, hits []pluginHit, buttons []pluginButton) ([]string, []pluginHit) {
	row := make([]widget.Button, len(buttons))
	for i, b := range buttons {
		row[i] = widget.NewButton(b.label, b.kind)
		row[i].Hover = (m.plugins.editing && m.plugins.form.focus == b.control) || m.plugins.hoverControl == b.control
	}
	line, starts := widget.ButtonRow(m.palette, row...)
	for i, b := range buttons {
		hits = append(hits, pluginHit{b.control, len(lines), starts[i], row[i].Width()})
	}
	return append(lines, line), hits
}
