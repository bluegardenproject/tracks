package plugins

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
)

// Source is where a plugin comes from: a git repository at a ref, or a
// local folder.
type Source struct {
	URL   string // a git URL; "" for a local folder
	Ref   string // a branch, tag or commit; "" for the remote's default
	Path  string // the plugin's folder in the repository, slash-separated; "" for its root
	Local string // a local folder's path, as given
}

// String is the source as the user wrote it: url[@ref], and " --path
// folder" for a subfolder.
func (s Source) String() string {
	out := s.URL
	if s.Local != "" {
		out = s.Local
	}
	if s.Ref != "" {
		out += "@" + s.Ref
	}
	if s.Path != "" {
		out += " --path " + s.Path
	}
	return out
}

// ParseSource reads `tracks plugin add`'s argument: a path (starting
// with /, ./, ../ or ~) is a local folder, anything else a git URL with
// an optional @ref.
func ParseSource(arg string) (Source, error) {
	return ParseSourcePath(arg, "")
}

// ParseSourcePath is ParseSource for a plugin in the subfolder folder
// of a git repository ("" for none). The arguments may instead be the
// GitHub tree form, https://github.com/<owner>/<repo>/tree/<ref>/<folder>.
func ParseSourcePath(arg, folder string) (Source, error) {
	src, err := parseSource(arg)
	if err != nil {
		return Source{}, err
	}
	if folder = strings.TrimSpace(folder); folder != "" {
		if src.Local != "" {
			return Source{}, errors.New("--path is for a git URL; give the plugin's own folder to link it")
		}
		if src.Path != "" {
			return Source{}, errors.New("the URL names a subfolder already; drop --path")
		}
		if src.Path, err = CleanPath(folder); err != nil {
			return Source{}, err
		}
	}
	return src, nil
}

// ParseAddLine reads what the Plugins tab's field takes: `tracks plugin
// add`'s argument, then an optional --path folder.
func ParseAddLine(line string) (Source, error) {
	line = strings.TrimSpace(line)
	if isLocal(line) && !strings.Contains(line, "--path") {
		return ParseSource(line)
	}
	fields := strings.Fields(line)
	var args []string
	folder := ""
	for i := 0; i < len(fields); i++ {
		switch f := fields[i]; {
		case f == "--path":
			if i+1 >= len(fields) {
				return Source{}, errors.New("--path needs a folder")
			}
			i++
			folder = fields[i]
		case strings.HasPrefix(f, "--path="):
			if folder = strings.TrimPrefix(f, "--path="); folder == "" {
				return Source{}, errors.New("--path needs a folder")
			}
		default:
			args = append(args, f)
		}
	}
	if len(args) > 1 {
		return Source{}, errors.New("give one git URL or folder, and --path <folder> for a subfolder")
	}
	arg := ""
	if len(args) == 1 {
		arg = args[0]
	}
	return ParseSourcePath(arg, folder)
}

// CleanPath checks a plugin's folder in its repository: relative, going
// nowhere above the repository's root, and not in git's own folder. It
// returns the folder cleaned, "" for the root.
func CleanPath(folder string) (string, error) {
	switch {
	case strings.ContainsAny(folder, "\\\x00\n"):
		return "", fmt.Errorf("--path %q isn't a folder in the repository: use / between folders", folder)
	case strings.HasPrefix(folder, "/") || strings.HasPrefix(folder, "~"):
		return "", fmt.Errorf("--path %s must be relative to the repository's root", folder)
	}
	for _, part := range strings.Split(folder, "/") {
		switch {
		case part == "..":
			return "", fmt.Errorf("--path %s leads out of the repository; name a folder inside it", folder)
		case strings.EqualFold(part, ".git"):
			return "", fmt.Errorf("--path %s is inside git's own folder; name the plugin's folder", folder)
		}
	}
	if clean := path.Clean(folder); clean != "." {
		return clean, nil
	}
	return "", nil
}

func parseSource(arg string) (Source, error) {
	arg = strings.TrimSpace(arg)
	if src, ok, err := parseTree(arg); ok {
		return src, err
	}
	switch {
	case arg == "":
		return Source{}, errors.New("give a git URL or a local folder")
	case isLocal(arg):
		return Source{Local: arg}, nil
	case strings.HasPrefix(arg, "-"):
		return Source{}, errors.New("a git URL can't start with -")
	}
	url, ref := splitRef(arg)
	if url == "" {
		return Source{}, errors.New("give a git URL before @")
	}
	if ref != "" && !validRef(ref) {
		return Source{}, errors.New("@" + ref + " isn't a branch, tag or commit")
	}
	return Source{URL: url, Ref: ref}, nil
}

// splitRef cuts the @ref off a git URL. The @ of a user (git@host:repo,
// https://user@host/repo) comes before the repo's path, a ref's after.
func splitRef(arg string) (url, ref string) {
	path := 0
	if scheme := strings.Index(arg, "://"); scheme >= 0 {
		if slash := strings.Index(arg[scheme+3:], "/"); slash >= 0 {
			path = scheme + 3 + slash
		} else {
			path = len(arg)
		}
	} else if colon := strings.Index(arg, ":"); colon >= 0 && !strings.Contains(arg[:colon], "/") {
		path = colon
	}
	at := strings.LastIndex(arg[path:], "@")
	if at < 0 {
		return arg, ""
	}
	return arg[:path+at], arg[path+at+1:]
}

// parseTree reads GitHub's tree form,
// https://github.com/<owner>/<repo>/tree/<ref>/<folder>. A ref with a /
// in it can't be told from the folder: use --path for it. Any other
// https://github.com/.../tree/... or /blob/... address is an error.
func parseTree(arg string) (Source, bool, error) {
	rest, ok := strings.CutPrefix(strings.TrimSuffix(arg, "/"), "https://github.com/")
	if !ok {
		return Source{}, false, nil
	}
	parts := strings.Split(rest, "/")
	if len(parts) < 3 || (parts[2] != "tree" && parts[2] != "blob") {
		return Source{}, false, nil
	}
	const form = "use https://github.com/<owner>/<repo>/tree/<ref>/<folder>, or the repository's URL with --path <folder>"
	if parts[2] == "blob" || len(parts) < 5 || strings.ContainsAny(rest, "?#@") || slices.Contains(parts, "") {
		return Source{}, true, fmt.Errorf("%s isn't a plugin's folder: %s", arg, form)
	}
	ref := parts[3]
	if !validRef(ref) {
		return Source{}, true, errors.New(ref + " isn't a branch, tag or commit")
	}
	folder, err := CleanPath(strings.Join(parts[4:], "/"))
	if err != nil {
		return Source{}, true, err
	}
	return Source{URL: "https://github.com/" + parts[0] + "/" + parts[1], Ref: ref, Path: folder}, true, nil
}

func validRef(ref string) bool {
	return !strings.HasPrefix(ref, "-") && !strings.ContainsAny(ref, " \t\n:^~?*[\\") && !strings.Contains(ref, "..")
}

// isLocal is true for a path: one starting with /, ./, ../ or ~, or
// one of ., .. and ~.
func isLocal(arg string) bool {
	return arg == "." || arg == ".." || arg == "~" ||
		strings.HasPrefix(arg, "/") || strings.HasPrefix(arg, "./") || strings.HasPrefix(arg, "../") || strings.HasPrefix(arg, "~/")
}
