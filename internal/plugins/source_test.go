package plugins

import (
	"strings"
	"testing"
)

func TestParseSource(t *testing.T) {
	tests := []struct {
		arg  string
		want Source
		err  bool
	}{
		{"https://github.com/acme/plugins.git", Source{URL: "https://github.com/acme/plugins.git"}, false},
		{"https://github.com/acme/plugins.git@v1.2", Source{URL: "https://github.com/acme/plugins.git", Ref: "v1.2"}, false},
		{"https://user@github.com/acme/plugins@main", Source{URL: "https://user@github.com/acme/plugins", Ref: "main"}, false},
		{"https://user@host", Source{URL: "https://user@host"}, false},
		{"git@github.com:acme/plugins.git", Source{URL: "git@github.com:acme/plugins.git"}, false},
		{"git@github.com:acme/plugins.git@feature/x", Source{URL: "git@github.com:acme/plugins.git", Ref: "feature/x"}, false},
		{"ssh://git@github.com/acme/p@0123abc", Source{URL: "ssh://git@github.com/acme/p", Ref: "0123abc"}, false},
		{"file:///srv/p@main", Source{URL: "file:///srv/p", Ref: "main"}, false},
		{"/home/u/plugins/acme", Source{Local: "/home/u/plugins/acme"}, false},
		{"./acme", Source{Local: "./acme"}, false},
		{"../acme", Source{Local: "../acme"}, false},
		{"~/acme", Source{Local: "~/acme"}, false},
		{".", Source{Local: "."}, false},
		{"", Source{}, true},
		{"--upload-pack=x", Source{}, true},
		{"https://h/r@-x", Source{}, true},
		{"https://h/r@a..b", Source{}, true},
		{"@main", Source{}, true},
	}
	for _, tt := range tests {
		got, err := ParseSource(tt.arg)
		if (err != nil) != tt.err || got != tt.want {
			t.Errorf("ParseSource(%q) = %+v, %v", tt.arg, got, err)
		}
	}
}

func TestParseSourcePath(t *testing.T) {
	const url = "https://github.com/acme/tracks-plugins"
	tests := []struct {
		arg, path string
		want      Source
		err       string // "" for none, else what the message holds
	}{
		{url, "planning", Source{URL: url, Path: "planning"}, ""},
		{url + "@v2", "plugins/planning/", Source{URL: url, Ref: "v2", Path: "plugins/planning"}, ""},
		{"git@github.com:acme/p.git", "./a//b", Source{URL: "git@github.com:acme/p.git", Path: "a/b"}, ""},
		{url, ".", Source{URL: url}, ""},
		{url + "/tree/main/planning", "", Source{URL: url, Ref: "main", Path: "planning"}, ""},
		{url + "/tree/v1.2/plugins/planning/", "", Source{URL: url, Ref: "v1.2", Path: "plugins/planning"}, ""},
		{url + ".git", "", Source{URL: url + ".git"}, ""},
		{url, "../x", Source{}, "leads out of the repository"},
		{url, "a/../../x", Source{}, "leads out of the repository"},
		{url, "/etc", Source{}, "relative to the repository"},
		{url, "~/x", Source{}, "relative to the repository"},
		{url, `a\b`, Source{}, "use / between folders"},
		{url, ".git/hooks", Source{}, "git's own folder"},
		{url, "a/.GIT", Source{}, "git's own folder"},
		{"/home/u/p", "sub", Source{}, "for a git URL"},
		{url + "/tree/main/a", "b", Source{}, "drop --path"},
		{url + "/tree/main", "", Source{}, "isn't a plugin's folder"},
		{url + "/tree/main/", "", Source{}, "isn't a plugin's folder"},
		{url + "/blob/main/plugin.yaml", "", Source{}, "isn't a plugin's folder"},
		{url + "/tree/main/a?x=1", "", Source{}, "isn't a plugin's folder"},
		{url + "/tree/main/a#b", "", Source{}, "isn't a plugin's folder"},
		{url + "/tree/main//a", "", Source{}, "isn't a plugin's folder"},
		{url + "/tree/main/a@v1", "", Source{}, "isn't a plugin's folder"},
		{url + "/tree/main/../a", "", Source{}, "leads out of the repository"},
		{url + "/tree/-x/a", "", Source{}, "isn't a branch, tag or commit"},
	}
	for _, tt := range tests {
		got, err := ParseSourcePath(tt.arg, tt.path)
		switch {
		case tt.err == "" && (err != nil || got != tt.want):
			t.Errorf("ParseSourcePath(%q, %q) = %+v, %v", tt.arg, tt.path, got, err)
		case tt.err != "" && (err == nil || !strings.Contains(err.Error(), tt.err)):
			t.Errorf("ParseSourcePath(%q, %q) = %+v, %v; want an error with %q", tt.arg, tt.path, got, err, tt.err)
		}
	}
}

func TestParseAddLine(t *testing.T) {
	const url = "https://github.com/acme/p"
	tests := []struct {
		line string
		want Source
		err  bool
	}{
		{url + "@v1 --path a/b", Source{URL: url, Ref: "v1", Path: "a/b"}, false},
		{"--path=a/b " + url, Source{URL: url, Path: "a/b"}, false},
		{"  " + url + "  ", Source{URL: url}, false},
		{url + "/tree/main/a", Source{URL: url, Ref: "main", Path: "a"}, false},
		{"~/p", Source{Local: "~/p"}, false},
		{"~/My Plugins/acme", Source{Local: "~/My Plugins/acme"}, false},
		{"--path=", Source{}, true},
		{url + " --path", Source{}, true},
		{url + " " + url, Source{}, true},
		{"--path a", Source{}, true},
		{url + " --path ../a", Source{}, true},
		{"", Source{}, true},
	}
	for _, tt := range tests {
		got, err := ParseAddLine(tt.line)
		if (err != nil) != tt.err || got != tt.want {
			t.Errorf("ParseAddLine(%q) = %+v, %v", tt.line, got, err)
		}
	}
}

func TestSourceString(t *testing.T) {
	got := Source{URL: "https://h/r", Ref: "v1", Path: "a/b"}.String()
	if got != "https://h/r@v1 --path a/b" {
		t.Errorf("String() = %q", got)
	}
}
