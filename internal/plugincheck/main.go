package plugincheck

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

// Main runs the program: args are the command line without the program
// name, and the result is the exit code. name is the command as the user
// types it, for the usage text.
//
// It takes the arguments of `tracks plugin check`: plugin folders and
// --json, in any order, with -- ending the flags.
func Main(name string, args []string, out, errOut io.Writer) int {
	folders, asJSON, help, err := parseArgs(name, args)
	switch {
	case help:
		fmt.Fprint(out, usage(name))
		return ExitOK
	case err != nil:
		fmt.Fprintln(errOut, "error:", err)
		return ExitUsage
	}
	results, allOK := Folders(folders)
	if asJSON {
		err = WriteJSON(out, results)
	} else {
		err = WriteText(out, results)
	}
	if err != nil {
		fmt.Fprintln(errOut, "error:", err)
		return ExitProblems
	}
	if !allOK {
		return ExitProblems
	}
	return ExitOK
}

func parseArgs(name string, args []string) (folders []string, asJSON, help bool, err error) {
	flagsDone := false
	for _, a := range args {
		switch {
		case flagsDone || a == "-" || !strings.HasPrefix(a, "-"):
			folders = append(folders, a)
		case a == "--":
			flagsDone = true
		case a == "-h" || a == "--help":
			return nil, false, true, nil
		case a == "--json" || a == "--json=true":
			asJSON = true
		case a == "--json=false":
			asJSON = false
		default:
			return nil, false, false, fmt.Errorf("unknown flag: %s", a)
		}
	}
	if len(folders) == 0 {
		return nil, false, false, errors.New("give at least one plugin folder: " + name + " <folder>...")
	}
	return folders, asJSON, false, nil
}

func usage(name string) string {
	return "Checks each plugin folder's plugin.yaml and referenced files using the same rules as install,\n" +
		"without touching the store, daemon, tmux or network.\n\n" +
		"Usage:\n  " + name + " [--json] <folder>...\n\n" +
		"Flags:\n  --json   output results as a JSON array\n\n" +
		"Exits 0 when every folder passes, 1 when any has problems, and 2 on usage errors.\n"
}
