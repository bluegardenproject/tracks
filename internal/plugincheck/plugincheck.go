// Package plugincheck is what `tracks plugin check` and the
// tracks-plugin-check program do: check plugin folders with the rules
// install follows and report the result as text or JSON. It imports only
// the plugin rules, so the program built on it stays small: no daemon,
// tmux, git, store or network code.
package plugincheck

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bluegardenproject/tracks/internal/plugin"
)

// Exit codes: 0 when every folder passes, 1 when any has problems, 2 on
// usage errors.
const (
	ExitOK       = 0
	ExitProblems = 1
	ExitUsage    = 2
)

// Result is what checking one folder found.
type Result struct {
	Folder   string    `json:"folder"`
	Name     string    `json:"name"`
	Protocol string    `json:"protocol"`
	OK       bool      `json:"ok"`
	Problems []Problem `json:"problems"`
	Warnings []string  `json:"warnings"`
}

// Problem is one thing wrong with a plugin; Field is empty when it isn't
// about a field of plugin.yaml.
type Problem struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// Folders checks each folder and reports whether all of them passed.
func Folders(folders []string) ([]Result, bool) {
	results := make([]Result, 0, len(folders))
	allOK := true
	for _, folder := range folders {
		loadDir := folder
		if strings.HasPrefix(folder, "~") {
			if resolved, err := absPath(folder); err == nil {
				loadDir = resolved
			}
		}
		m, warnings, err := plugin.Load(loadDir)
		res := Result{
			Folder:   folder,
			Problems: []Problem{},
			Warnings: []string{},
		}
		if len(warnings) > 0 {
			res.Warnings = slices.Clone(warnings)
		}
		if err == nil {
			res.OK = true
			res.Name = m.Name
			res.Protocol = m.Protocol.String()
		} else {
			allOK = false
			var ps plugin.Problems
			if errors.As(err, &ps) {
				for _, p := range ps {
					res.Problems = append(res.Problems, Problem{Field: p.Field, Message: p.Message})
				}
			} else {
				res.Problems = append(res.Problems, Problem{Message: err.Error()})
			}
		}
		results = append(results, res)
	}
	return results, allOK
}

// WriteText prints the results for a person: an "ok" line per good
// folder, a line per problem, and the warnings.
func WriteText(out io.Writer, results []Result) error {
	for _, r := range results {
		if r.OK {
			if _, err := fmt.Fprintf(out, "ok %s (%s, protocol %s)\n", r.Folder, r.Name, r.Protocol); err != nil {
				return err
			}
		} else {
			manifest := filepath.Join(r.Folder, plugin.File)
			for _, p := range r.Problems {
				var err error
				if p.Field != "" {
					_, err = fmt.Fprintf(out, "%s: %s: %s\n", manifest, p.Field, p.Message)
				} else {
					_, err = fmt.Fprintf(out, "%s: %s\n", manifest, p.Message)
				}
				if err != nil {
					return err
				}
			}
		}
		for _, w := range r.Warnings {
			if _, err := fmt.Fprintf(out, "warning: %s\n", w); err != nil {
				return err
			}
		}
	}
	return nil
}

// WriteJSON prints the results as an indented JSON array.
func WriteJSON(out io.Writer, results []Result) error {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(results)
}

// absPath makes p absolute, expanding a leading ~ to the home directory.
func absPath(p string) (string, error) {
	if rest, ok := strings.CutPrefix(p, "~"); ok && (rest == "" || rest[0] == '/') {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, rest), nil
	}
	return filepath.Abs(p)
}
