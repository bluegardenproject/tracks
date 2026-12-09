package claude

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// ReadRules returns the permission rules that let Claude Code read, and
// only read, the files under each folder in dirs, in the form
// permissions.allow takes. A folder is an absolute path, written with a
// leading "//" as Claude Code's rules need; one Read rule covers Grep and
// Glob too. Allow rules apply only when both the path Claude asks for and
// the file it resolves to match, so a folder behind a symlink needs the
// link's path and its target's: pass both. The rules are gitignore
// patterns and Claude Code documents no escape for their wildcards, so a
// folder whose path holds one, or isn't absolute, is refused.
func ReadRules(dirs ...string) ([]string, error) {
	var rules []string
	for _, d := range dirs {
		if !filepath.IsAbs(d) {
			return nil, fmt.Errorf("%q isn't an absolute path", d)
		}
		d = filepath.Clean(d)
		if d == string(filepath.Separator) {
			return nil, fmt.Errorf("the root folder can't be a folder to read")
		}
		if i := strings.IndexFunc(d, unmatchable); i >= 0 {
			return nil, fmt.Errorf("%q has the character %q, which Claude Code's permission rules can't match literally", d, d[i:i+1])
		}
		rule := "Read(/" + d + "/**)"
		if !slices.Contains(rules, rule) {
			rules = append(rules, rule)
		}
	}
	return rules, nil
}

func unmatchable(r rune) bool {
	return r < ' ' || r == 0x7f || strings.ContainsRune(`*?[]\`, r)
}
