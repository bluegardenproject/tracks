// Package watermark marks GitHub PR comments Tracks posts so Tracks and
// the user can tell them from personal ones.
package watermark

import "strings"

// Marker is the hidden HTML comment appended to every PR comment or
// review reply Tracks posts.
const Marker = "<!-- tracks -->"

// Has reports whether body carries the Tracks watermark.
func Has(body string) bool {
	return strings.Contains(body, Marker)
}

// Stamp appends Marker to body after a blank line, trimming trailing
// whitespace. It returns "" for blank text and leaves text that already
// carries Marker unchanged.
func Stamp(body string) string {
	trimmed := strings.TrimRight(body, " \t\r\n")
	if strings.TrimSpace(trimmed) == "" {
		return ""
	}
	if Has(trimmed) {
		return trimmed
	}
	return trimmed + "\n\n" + Marker
}
