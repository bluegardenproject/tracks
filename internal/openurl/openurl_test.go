package openurl

import (
	"slices"
	"strings"
	"testing"
)

func TestCommand(t *testing.T) {
	const link = "https://github.com/acme/api/pull/12?x=1&y=a;b#c"
	for _, tc := range []struct {
		goos, name string
	}{{"darwin", "open"}, {"linux", "xdg-open"}} {
		name, args, err := Command(tc.goos, link)
		if err != nil || name != tc.name || !slices.Equal(args, []string{link}) {
			t.Errorf("%s: %q %q, %v", tc.goos, name, args, err)
		}
	}
	if _, _, err := Command("windows", link); err == nil || !strings.Contains(err.Error(), "windows") {
		t.Errorf("windows: %v", err)
	}
}

func TestCheck(t *testing.T) {
	for _, ok := range []string{
		"https://github.com/acme/api/pull/12",
		"https://app.datadoghq.eu/logs?query=service%3Aapi&from_ts=1",
		"https://example.com:8443/a",
	} {
		if err := Check(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{
		"",
		"http://example.com/",
		"HTTP://example.com/",
		"file:///etc/passwd",
		"javascript:alert(1)",
		"ftp://example.com/",
		"mailto:a@b.c",
		"-a",
		"example.com",
		"/etc/passwd",
		"https:example.com",
		"https:///a",
		"https://:443/",
		"https://me@example.com/",
		"https://me:pw@example.com/",
		"https://example.com/a b",
		"https://example.com/a\nb",
		"https://example.com/\x1b]8;;",
		"https://example.com/" + strings.Repeat("a", MaxLen),
		" https://example.com/",
		"open -a Calculator",
	} {
		if err := Check(bad); err == nil {
			t.Errorf("%q may open", bad)
		}
		if _, _, err := Command("darwin", bad); err == nil {
			t.Errorf("%q has a command", bad)
		}
	}
}

func TestLimitedKeepsTheStartOfStderr(t *testing.T) {
	var l limited
	for range 10 {
		if n, err := l.Write([]byte(strings.Repeat("x", 500))); n != 500 || err != nil {
			t.Fatalf("Write = %d, %v", n, err)
		}
	}
	if len(l.String()) != maxStderr {
		t.Errorf("kept %d bytes, want %d", len(l.String()), maxStderr)
	}
}
