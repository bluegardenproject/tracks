package check

import (
	"strings"

	"github.com/bluegardenproject/tracks/internal/termtext"
)

// TailLines is how many of a run's last lines its result shows.
const TailLines = 50

// Tail is the last n lines of out, a run's output, as a terminal would
// have left them: escape sequences and invisible format characters
// dropped, and a line redrawn after a carriage return kept as last
// drawn. The first line is dropped when out may start inside it, as
// the end of a longer log does.
func Tail(out []byte, n int, partial bool) []string {
	text := strings.ReplaceAll(string(out), "\r\n", "\n")
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if partial && len(lines) > 1 {
		lines = lines[1:]
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	for i, l := range lines {
		if j := strings.LastIndexByte(l, '\r'); j >= 0 {
			l = l[j+1:]
		}
		lines[i] = strings.TrimRight(termtext.Multiline(l), " \t")
	}
	if len(lines) == 1 && lines[0] == "" {
		return nil
	}
	return lines
}
