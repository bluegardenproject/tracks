package tracksview

import (
	"slices"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/internal/plugin"
	"github.com/bluegardenproject/tracks/internal/ui/source"
	"github.com/bluegardenproject/tracks/internal/ui/widget"
)

// pluginControl is a focusable or clickable control in the Plugins
// tab's right pane. Setting fields start at pctlSetting.
type pluginControl int

const (
	pctlNone pluginControl = iota
	pctlSource
	pctlAdd
	pctlApprove
	pctlDecline
	pctlUpdate
	pctlToggle
	pctlRemove
	pctlSaveSettings
	pctlPromptSave
	pctlPromptDiscard
	pctlPromptCancel
	pctlSetting // setting i is pctlSetting + pluginControl(i)
)

func (c pluginControl) settingIndex() (int, bool) {
	if c >= pctlSetting {
		return int(c - pctlSetting), true
	}
	return 0, false
}

// pluginSettingField is one manifest setting in the details form.
type pluginSettingField struct {
	schema   plugin.Setting
	input    textinput.Model // for free-text string and int
	boolVal  bool            // for bool
	valueIdx int             // for string with Values
	orig     any             // canonical original value
	err      string
}

func newPluginSettingField(s plugin.Setting, val any, width int) pluginSettingField {
	f := pluginSettingField{schema: s, orig: val}
	switch {
	case s.Type == "bool":
		b, _ := val.(bool)
		f.boolVal = b
	case s.Type == "string" && len(s.Values) > 0:
		str, _ := val.(string)
		idx := slices.Index(s.Values, str)
		if idx < 0 {
			idx = 0
		}
		f.valueIdx = idx
	default:
		placeholder := plugin.FormatSetting(s.Default)
		if placeholder == "" {
			placeholder = s.Type
		}
		in := widget.NewInput(1024, placeholder)
		in.SetWidth(width)
		in.SetValue(plugin.FormatSetting(val))
		f.input = in
	}
	return f
}

func (f pluginSettingField) isInput() bool {
	return f.schema.Type == "int" || (f.schema.Type == "string" && len(f.schema.Values) == 0)
}

func (f pluginSettingField) isEnum() bool {
	return f.schema.Type == "string" && len(f.schema.Values) > 0
}

func (f pluginSettingField) current() (any, error) {
	switch {
	case f.schema.Type == "bool":
		return f.boolVal, nil
	case f.isEnum():
		return f.schema.Values[f.valueIdx], nil
	default:
		return plugin.ParseSetting(f.schema, f.input.Value())
	}
}

func (f pluginSettingField) dirty() bool {
	switch {
	case f.schema.Type == "bool":
		b, _ := f.orig.(bool)
		return f.boolVal != b
	case f.isEnum():
		s, _ := f.orig.(string)
		return f.schema.Values[f.valueIdx] != s
	default:
		return f.input.Value() != plugin.FormatSetting(f.orig)
	}
}

func (f *pluginSettingField) cycle(delta int) {
	if !f.isEnum() {
		return
	}
	n := len(f.schema.Values)
	f.valueIdx = (f.valueIdx + delta%n + n) % n
	f.err = ""
}

// pluginForm holds the Add input or the selected plugin's settings form.
type pluginForm struct {
	addInput textinput.Model
	addErr   string
	settings []pluginSettingField
	focus    pluginControl
	width    int
}

func newAddPluginForm(width int) pluginForm {
	in := widget.NewInput(4096, "https://github.com/org/plugin[@ref] or ~/src/my-plugin")
	in.SetWidth(width)
	return pluginForm{addInput: in, focus: pctlSource, width: width}
}

func newDetailPluginForm(e source.PluginEntry, width int) pluginForm {
	f := pluginForm{focus: pctlUpdate, width: width}
	for _, s := range e.SettingsSchema {
		f.settings = append(f.settings, newPluginSettingField(s, e.Settings[s.Name], width))
	}
	return f
}

func (f *pluginForm) setWidth(width int) {
	f.width = width
	f.addInput.SetWidth(width)
	for i := range f.settings {
		if f.settings[i].isInput() {
			f.settings[i].input.SetWidth(width)
		}
	}
}

func (f *pluginForm) dirty() bool {
	for i := range f.settings {
		if f.settings[i].dirty() {
			return true
		}
	}
	return false
}

func (f *pluginForm) validate() (map[string]any, int) {
	out := make(map[string]any, len(f.settings))
	firstBad := -1
	for i := range f.settings {
		v, err := f.settings[i].current()
		if err != nil {
			if se, isSE := err.(plugin.SettingError); isSE {
				f.settings[i].err = se.Message
			} else {
				f.settings[i].err = err.Error()
			}
			if firstBad < 0 {
				firstBad = i
			}
			continue
		}
		f.settings[i].err = ""
		out[f.settings[i].schema.Name] = v
	}
	return out, firstBad
}

func (f *pluginForm) blurAll() {
	f.addInput.Blur()
	for i := range f.settings {
		if f.settings[i].isInput() {
			f.settings[i].input.Blur()
		}
	}
}

func (f *pluginForm) input(c pluginControl) *textinput.Model {
	if c == pctlSource {
		return &f.addInput
	}
	if i, ok := c.settingIndex(); ok && i < len(f.settings) && f.settings[i].isInput() {
		return &f.settings[i].input
	}
	return nil
}

func (f *pluginForm) setFocus(c pluginControl) tea.Cmd {
	f.blurAll()
	f.focus = c
	if in := f.input(c); in != nil {
		return in.Focus()
	}
	return nil
}
