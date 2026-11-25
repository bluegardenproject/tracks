package plugin

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Bases are the built-in track kinds a track type may extend.
var Bases = []string{"work", "ask", "plan"}

// Reserved names a component can't take: the built-in track kinds and
// the relay's own handles.
var reserved = []string{"work", "ask", "plan", "review", "doc", "reviewer", "track", "tracks", "github", "user"}

// Lifecycles, permissions and the relay kinds a train may send.
var (
	Lifecycles  = []string{"one-shot", "long-running"}
	Permissions = []string{"read", "commands", "write"}
	Sends       = []string{"report", "event", "question", "answer"}
	// GitLevels are the git access a read-only train may ask for, the
	// narrowest first: local read-only git, then also GitHub's pull
	// request reads through the user's gh login.
	GitLevels = []string{"read", "pr"}
)

// SettingTypes are the types a setting may have.
var SettingTypes = []string{"string", "bool", "int"}

var (
	nameRE    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	settingRE = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	hostRE    = regexp.MustCompile(`^(\*\.)?([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)*[a-z0-9]([a-z0-9-]*[a-z0-9])?(:[0-9]{1,5})?$`)
	eventRE   = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)
	serverRE  = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9 ._()&-]*[A-Za-z0-9._()&-])?$`)
)

// maxServerName is the longest requires_mcp entry or tool name, in
// characters.
const maxServerName = 100

// toolsMinor is the protocol minor that introduced requires_mcp's tools.
const toolsMinor = 4

// gitMinor is the protocol minor that introduced a train's git access.
const gitMinor = 5

// toolRE is a tool name as an MCP server lists it, which Claude Code
// carries into the tool's name unchanged.
var toolRE = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]*$`)

// maxName is the longest plugin or component name.
const maxName = 40

// maxDescription is the longest setting description, in characters.
const maxDescription = 200

// descriptionMinor is the protocol minor that introduced a setting's
// description.
const descriptionMinor = 2

// MaxDisplayName is the longest display name, in characters.
const MaxDisplayName = 32

// displayNameMinor is the protocol minor that introduced the display
// name.
const displayNameMinor = 3

// ValidName reports whether name can be a plugin's or a component's:
// it names folders and relay handles.
func ValidName(name string) bool { return len(name) <= maxName && nameRE.MatchString(name) }

// checker gathers a manifest's problems.
type checker struct {
	problems Problems
	warnings []string
}

func (c *checker) add(field, format string, args ...any) {
	c.problems = append(c.problems, Problem{Field: field, Message: fmt.Sprintf(format, args...)})
}

// Check returns m's warnings and problems.
func Check(m Manifest) ([]string, Problems) {
	c := &checker{}
	c.protocol(m.Protocol)
	c.name("name", m.Name)
	c.line("display_name", m.DisplayName, MaxDisplayName, displayNameMinor, m.Protocol)
	c.engines(m.Engines)
	c.settings(m.Settings, m.Protocol)
	c.components(m)
	return c.warnings, c.problems
}

func (c *checker) protocol(v Version) {
	switch {
	case !v.Set:
		c.add("protocol", "is missing; this Tracks speaks protocol %d", ProtocolMajor)
	case v.Major != ProtocolMajor:
		c.add("protocol", "is %s, but this Tracks speaks protocol %d only", v, ProtocolMajor)
	case v.Minor > ProtocolMinor:
		c.warnings = append(c.warnings, fmt.Sprintf(
			"The plugin is written for protocol %s and this Tracks speaks %d.%d: what's newer is ignored. Update Tracks to use all of it.",
			v, ProtocolMajor, ProtocolMinor))
	}
}

func (c *checker) name(field, name string) {
	switch {
	case name == "":
		c.add(field, "is missing")
	case !ValidName(name):
		c.add(field, "%q should be up to %d lowercase letters, digits and dashes, starting with a letter or digit", name, maxName)
	}
}

func (c *checker) engines(engines []string) {
	seen := map[string]bool{}
	for i, e := range engines {
		field := fmt.Sprintf("engines[%d]", i)
		switch {
		case !slices.Contains(Engines, e):
			c.add(field, "%q isn't an engine; use %s", e, orList(Engines))
		case seen[e]:
			c.add(field, "%s is listed twice", e)
		}
		seen[e] = true
	}
}

func (c *checker) settings(settings []Setting, v Version) {
	seen := map[string]bool{}
	for i, s := range settings {
		field := fmt.Sprintf("settings[%d]", i)
		switch {
		case s.Name == "":
			c.add(field+".name", "is missing")
		case !settingRE.MatchString(s.Name):
			c.add(field+".name", "%q should be lowercase letters, digits and underscores, starting with a letter", s.Name)
		case seen[s.Name]:
			c.add(field+".name", "another setting is called %s", s.Name)
		}
		seen[s.Name] = true
		c.description(field+".description", s.Description, v)
		if !slices.Contains(SettingTypes, s.Type) {
			c.add(field+".type", "%q isn't a type; use %s", s.Type, orList(SettingTypes))
			continue
		}
		c.values(field, s)
		if s.Default != nil && !defaultFits(s) {
			c.add(field+".default", "%v doesn't fit the setting's type%s", s.Default, valuesHint(s))
		}
	}
}

// description checks a setting's description: one line of plain text,
// and only in a manifest written for protocol 1.2 or later, since older
// Tracks refuse the field.
func (c *checker) description(field, d string, v Version) {
	c.line(field, d, maxDescription, descriptionMinor, v)
}

// line checks an optional field that is one line of plain text of up to
// limit characters, and only in a manifest written for protocol 1.minor
// or later, since older Tracks refuse the field.
func (c *checker) line(field, d string, limit, minor int, v Version) {
	switch {
	case d == "":
		return
	case strings.TrimSpace(d) == "":
		c.add(field, "is blank; write a line of text or leave it out")
	case !plainLine(d):
		c.add(field, "should be one line of plain text, without line breaks or control characters")
	case utf8.RuneCountInString(d) > limit:
		c.add(field, "is %d characters; keep it to %d or fewer", utf8.RuneCountInString(d), limit)
	}
	if v.Set && v.Major == ProtocolMajor && v.Minor < minor {
		c.add(field, "needs protocol %d.%d; this manifest says protocol %s", ProtocolMajor, minor, v)
	}
}

// plainLine reports whether s is valid UTF-8 without control characters,
// line separators, or invisible format characters (such as BiDi overrides
// and zero-width spaces), while keeping ZWNJ, ZWJ, and subdivision tag
// characters intact.
func plainLine(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	return !strings.ContainsFunc(s, func(r rune) bool {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return true
		}
		if unicode.Is(unicode.Cf, r) {
			return r != '\u200c' && r != '\u200d' && !(r >= 0xE0020 && r <= 0xE007F)
		}
		return false
	})
}

func (c *checker) values(field string, s Setting) {
	if len(s.Values) == 0 {
		return
	}
	if s.Type != "string" {
		c.add(field+".values", "only string settings can list their values")
		return
	}
	if dup := firstDuplicate(s.Values); dup != "" {
		c.add(field+".values", "%q is listed twice", dup)
	}
}

// defaultFits reports whether s's default is of its type and among its
// values.
func defaultFits(s Setting) bool {
	switch s.Type {
	case "bool":
		_, ok := s.Default.(bool)
		return ok
	case "int":
		_, ok := s.Default.(int)
		return ok
	}
	v, ok := s.Default.(string)
	return ok && (len(s.Values) == 0 || slices.Contains(s.Values, v))
}

func valuesHint(s Setting) string {
	if s.Type == "string" && len(s.Values) > 0 {
		return " or isn't one of " + orList(s.Values)
	}
	return " (" + s.Type + ")"
}

func (c *checker) components(m Manifest) {
	if len(m.Components) == 0 {
		c.add("components", "the plugin brings no components; add a train or a track")
		return
	}
	trains := map[string]bool{}
	for _, comp := range m.Components {
		if comp.Kind == Train {
			trains[comp.Name] = true
		}
	}
	seen := map[string]bool{}
	for i, comp := range m.Components {
		field := fmt.Sprintf("components[%d]", i)
		c.name(field+".name", comp.Name)
		switch {
		case slices.Contains(reserved, comp.Name):
			c.add(field+".name", "%s is Tracks' own; pick another name", comp.Name)
		case comp.Name != "" && seen[comp.Name]:
			c.add(field+".name", "another component is called %s", comp.Name)
		}
		seen[comp.Name] = true
		c.path(field+".brief", comp.Brief)
		c.paths(field+".context", comp.Context)
		switch comp.Kind {
		case Track:
			c.track(field, comp, trains, m.Engines)
		case Train:
			c.train(field, comp, m.Engines, m.Protocol)
		case "":
			c.add(field+".kind", "is missing; use train or track")
		default:
			c.add(field+".kind", "%q isn't a kind; use train or track", comp.Kind)
		}
	}
}

func (c *checker) requiresMCP(field string, reqs []MCPRequirement, v Version) {
	seen := map[string]bool{}
	for i, r := range reqs {
		f := fmt.Sprintf("%s.requires_mcp[%d]", field, i)
		switch {
		case utf8.RuneCountInString(r.Server) > maxServerName:
			c.add(f, "%q is longer than %d characters", r.Server, maxServerName)
		case !serverRE.MatchString(r.Server):
			c.add(f, "%q isn't an MCP server's or connector's name: start with a letter or digit, then letters, digits, spaces and . _ - ( ) &, with no trailing space", r.Server)
		}
		key := strings.TrimPrefix(strings.ToLower(strings.Join(strings.Fields(r.Server), " ")), "claude.ai ")
		if key != "" && seen[key] {
			c.add(f, "%q is listed twice", r.Server)
		}
		seen[key] = true
		if r.Tools == nil && !r.mapped {
			continue
		}
		if v.Set && v.Major == ProtocolMajor && v.Minor < toolsMinor {
			c.add(f, "written as server and tools, which needs protocol %d.%d; this manifest says protocol %s", ProtocolMajor, toolsMinor, v)
		}
		if r.Tools != nil && len(r.Tools) == 0 {
			c.add(f+".tools", "is empty; list the tools the train may use, or leave tools out for all of them")
		}
		tools := map[string]bool{}
		for j, t := range r.Tools {
			tf := fmt.Sprintf("%s.tools[%d]", f, j)
			switch {
			case utf8.RuneCountInString(t) > maxServerName:
				c.add(tf, "%q is longer than %d characters", t, maxServerName)
			case !toolRE.MatchString(t):
				c.add(tf, "%q isn't a tool's name as the server lists it: letters, digits, _ and -, no wildcards", t)
			case tools[t]:
				c.add(tf, "%q is listed twice", t)
			}
			tools[t] = true
		}
	}
}

func (c *checker) track(field string, comp Component, trains map[string]bool, engines []string) {
	switch {
	case comp.Base == "":
		c.add(field+".base", "is missing; a track type extends %s", orList(Bases))
	case comp.Base == "review" || comp.Base == "doc":
		c.add(field+".base", "%s tracks can't be extended yet; use %s", comp.Base, orList(Bases))
	case !slices.Contains(Bases, comp.Base):
		c.add(field+".base", "%q isn't a track kind; use %s", comp.Base, orList(Bases))
	}
	for i, t := range comp.Trains {
		if t != "reviewer" && !trains[t] {
			c.add(fmt.Sprintf("%s.trains[%d]", field, i), "%q is neither reviewer nor a train of this plugin", t)
		}
	}
	for i, a := range comp.Actions {
		if strings.TrimSpace(a) == "" {
			c.add(fmt.Sprintf("%s.actions[%d]", field, i), "is empty")
		}
	}
	c.defaults(field, comp.Defaults, engines)
	for _, f := range trainFields(comp) {
		c.add(field+"."+f, "is for train components only")
	}
}

func (c *checker) defaults(field string, d *Defaults, engines []string) {
	if d == nil || d.Engine == "" {
		return
	}
	allowed := engines
	if len(allowed) == 0 {
		allowed = Engines
	}
	if !slices.Contains(allowed, d.Engine) {
		c.add(field+".defaults.engine", "%q isn't one of the plugin's engines (%s)", d.Engine, orList(allowed))
	}
}

func (c *checker) train(field string, comp Component, engines []string, v Version) {
	c.oneOf(field+".lifecycle", comp.Lifecycle, Lifecycles)
	c.oneOf(field+".permissions", comp.Permissions, Permissions)
	c.git(field, comp, v)
	for i, h := range comp.Hosts {
		if !hostRE.MatchString(h) {
			c.add(fmt.Sprintf("%s.hosts[%d]", field, i), "%q isn't a host name such as api.example.com or *.example.com", h)
		}
	}
	c.paths(field+".mcp", comp.MCP)
	c.requiresMCP(field, comp.RequiresMCP, v)
	c.defaults(field, comp.Defaults, engines)
	if r := comp.Relay; r != nil {
		for i, k := range r.Sends {
			f := fmt.Sprintf("%s.relay.sends[%d]", field, i)
			switch {
			case k == "notice":
				c.add(f, "notices are Tracks' own; use %s", orList(Sends))
			case k == "message":
				c.add(f, "messages are the track's own; use %s", orList(Sends))
			case !slices.Contains(Sends, k):
				c.add(f, "%q isn't a kind of message; use %s", k, orList(Sends))
			}
		}
		for i, e := range r.Subscribes {
			if !eventRE.MatchString(e) {
				c.add(fmt.Sprintf("%s.relay.subscribes[%d]", field, i), "%q isn't an event such as github.ci_failed", e)
			}
		}
	}
	for _, f := range trackFields(comp) {
		c.add(field+"."+f, "is for track components only")
	}
}

// git checks a train's git access: a known level, for a train that has
// no shell already, in a manifest written for protocol 1.5 or later.
func (c *checker) git(field string, comp Component, v Version) {
	if comp.Git == "" {
		return
	}
	f := field + ".git"
	if !slices.Contains(GitLevels, comp.Git) {
		c.add(f, "%q isn't allowed; use %s", comp.Git, orList(GitLevels))
	}
	if comp.Permissions == "commands" || comp.Permissions == "write" {
		c.add(f, "is for permissions: read; a train with permissions: %s has a shell already", comp.Permissions)
	}
	if v.Set && v.Major == ProtocolMajor && v.Minor < gitMinor {
		c.add(f, "needs protocol %d.%d; this manifest says protocol %s", ProtocolMajor, gitMinor, v)
	}
}

func (c *checker) oneOf(field, v string, allowed []string) {
	switch {
	case v == "":
		c.add(field, "is missing; use %s", orList(allowed))
	case !slices.Contains(allowed, v):
		c.add(field, "%q isn't allowed; use %s", v, orList(allowed))
	}
}

func (c *checker) paths(field string, ps []string) {
	for i, p := range ps {
		c.path(fmt.Sprintf("%s[%d]", field, i), p)
	}
}

// path checks that p names something inside the plugin's folder.
func (c *checker) path(field, p string) {
	switch {
	case p == "":
		c.add(field, "is missing")
	case !Inside(p):
		c.add(field, "%q should be a path inside the plugin's folder, such as briefs/main.md", p)
	}
}

// Inside reports whether p, a manifest's path, stays inside the
// plugin's folder: relative, without .. leading out, and not the
// folder itself.
func Inside(p string) bool {
	if strings.Contains(p, "\\") || strings.ContainsRune(p, 0) || path.IsAbs(p) {
		return false
	}
	clean := path.Clean(p)
	return clean != "." && clean != ".." && !strings.HasPrefix(clean, "../")
}

func trainFields(c Component) []string {
	var set []string
	for _, f := range []struct {
		name string
		set  bool
	}{
		{"lifecycle", c.Lifecycle != ""},
		{"permissions", c.Permissions != ""},
		{"git", c.Git != ""},
		{"hosts", len(c.Hosts) > 0},
		{"mcp", len(c.MCP) > 0},
		{"requires_mcp", len(c.RequiresMCP) > 0},
		{"relay", c.Relay != nil},
	} {
		if f.set {
			set = append(set, f.name)
		}
	}
	return set
}

func trackFields(c Component) []string {
	var set []string
	for _, f := range []struct {
		name string
		set  bool
	}{
		{"base", c.Base != ""},
		{"trains", len(c.Trains) > 0},
		{"actions", len(c.Actions) > 0},
	} {
		if f.set {
			set = append(set, f.name)
		}
	}
	return set
}

func firstDuplicate(vs []string) string {
	seen := map[string]bool{}
	for _, v := range vs {
		if seen[v] {
			return v
		}
		seen[v] = true
	}
	return ""
}

// orList joins vs as "a, b or c".
func orList(vs []string) string {
	if len(vs) < 2 {
		return strings.Join(vs, "")
	}
	return strings.Join(vs[:len(vs)-1], ", ") + " or " + vs[len(vs)-1]
}
