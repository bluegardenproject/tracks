// Command tracks-plugin-check checks plugin folders with the rules
// `tracks plugin check` follows, for the CI of a plugin repository: it
// has the checker and nothing else of Tracks.
package main

import (
	"os"

	"github.com/bluegardenproject/tracks/internal/plugincheck"
)

func main() {
	os.Exit(plugincheck.Main("tracks-plugin-check", os.Args[1:], os.Stdout, os.Stderr))
}
