package gitgate

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// A flag's value: none, one that must be given, or one that may be.
type valueMode int

const (
	noValue valueMode = iota
	needsValue
	maybeValue
)

// A short flag's kind: alone (and in a cluster such as -in), with a
// number attached (-U3), with text attached (-Gre), or with its value
// the next word (grep -e pattern). Number and text may be left out where
// the kind says so.
type shortKind int

const (
	shortBare shortKind = iota
	shortNum
	shortNumOpt
	shortText
	shortTextOpt
	shortNext
)

// spec is the flags of one subcommand, exact.
type spec struct {
	long   map[string]valueMode
	short  map[byte]shortKind
	digits bool // -5, as log's -<n>
}

// parseSpec reads the flags in s, separated by spaces:
//
//	--name        a long flag, no value
//	--name=       a long flag with its value attached
//	--name[=]     a long flag whose value may be attached
//	-x            a short flag
//	-x# / -x#?    a short flag with a number attached, or an optional one
//	-x* / -x*?    a short flag with text attached, or optional text
//	-x+           a short flag whose value is the next word
//	-#            a number as a flag (-5)
func parseSpec(parts ...string) spec {
	sp := spec{long: map[string]valueMode{}, short: map[byte]shortKind{}}
	for _, part := range parts {
		for _, f := range strings.Fields(part) {
			switch {
			case f == "-#":
				sp.digits = true
			case strings.HasPrefix(f, "--"):
				switch {
				case strings.HasSuffix(f, "[=]"):
					sp.long[strings.TrimSuffix(f, "[=]")] = maybeValue
				case strings.HasSuffix(f, "="):
					sp.long[strings.TrimSuffix(f, "=")] = needsValue
				default:
					sp.long[f] = noValue
				}
			default:
				kind := shortBare
				switch f[2:] {
				case "#":
					kind = shortNum
				case "#?":
					kind = shortNumOpt
				case "*":
					kind = shortText
				case "*?":
					kind = shortTextOpt
				case "+":
					kind = shortNext
				}
				sp.short[f[1]] = kind
			}
		}
	}
	return sp
}

// names lists the spec's flags, for a refusal to say what's allowed.
func (sp spec) names() string {
	var out []string
	for f, m := range sp.long {
		switch m {
		case needsValue:
			f += "="
		case maybeValue:
			f += "[=]"
		}
		out = append(out, f)
	}
	for c, k := range sp.short {
		f := "-" + string(c)
		switch k {
		case shortNum, shortNumOpt:
			f += "<n>"
		case shortText, shortTextOpt:
			f += "<text>"
		}
		out = append(out, f)
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

func digits(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

// flag checks one word that starts with -. It says whether the flag
// takes the next word as its value, or why it isn't allowed.
func (sp spec) flag(arg string) (next bool, reason string) {
	if strings.HasPrefix(arg, "--") {
		name, value, has := strings.Cut(arg, "=")
		mode, ok := sp.long[name]
		switch {
		case !ok:
			return false, "isn't on the list"
		case mode == noValue && has:
			return false, "takes no value"
		case mode == needsValue && (!has || value == ""):
			return false, "needs its value attached, as " + name + "=<value>"
		}
		return false, ""
	}
	if arg == "-" {
		return false, "would read the standard input"
	}
	if sp.digits && digits(arg[1:]) {
		return false, ""
	}
	kind, ok := sp.short[arg[1]]
	if !ok {
		return false, "isn't on the list"
	}
	rest := arg[2:]
	switch kind {
	case shortBare:
		for i := 1; i < len(arg); i++ {
			if k, ok := sp.short[arg[i]]; !ok || k != shortBare {
				return false, "isn't on the list (letters together must each be a flag without a value)"
			}
		}
	case shortNum:
		if !digits(rest) {
			return false, "needs a number attached, as " + arg[:2] + "<n>"
		}
	case shortNumOpt:
		if rest != "" && !digits(rest) {
			return false, "takes a number, or nothing"
		}
	case shortText:
		if rest == "" {
			return false, "needs its value attached, as " + arg[:2] + "<value>"
		}
	case shortNext:
		if rest != "" {
			return false, "takes its value as the next word"
		}
		return true, ""
	}
	return false, ""
}

// check walks the words after the subcommand: every word starting with -
// before a -- is checked against sp, every other word names a revision or
// a path, and may not leave the working directory.
func (sp spec) check(sub string, args []word) string {
	paths := false
	for i := 0; i < len(args); i++ {
		a := args[i].text
		if !paths && a == "--" {
			paths = true
			continue
		}
		if !paths && strings.HasPrefix(a, "-") {
			next, why := sp.flag(a)
			if why != "" {
				return fmt.Sprintf("git %s %s %s. Flags allowed for git %s: %s.", sub, a, why, sub, sp.names())
			}
			if next {
				if i+1 >= len(args) {
					return fmt.Sprintf("git %s %s needs a value after it.", sub, a)
				}
				i++
			}
			if why := valueOutside(a); why != "" {
				return fmt.Sprintf("git %s %s %s.", sub, a, why)
			}
			continue
		}
		if outside(a) {
			return fmt.Sprintf("git %s %s names a path outside the working directory; give paths inside it, relative to it.", sub, a)
		}
	}
	return ""
}

// valueOutside refuses the flags whose attached value is a path out of
// the working directory.
func valueOutside(arg string) string {
	var path string
	switch {
	case strings.HasPrefix(arg, "--relative="):
		path = strings.TrimPrefix(arg, "--relative=")
	case strings.HasPrefix(arg, "-L"):
		if i := strings.LastIndexByte(arg, ':'); i >= 0 {
			path = arg[i+1:]
		}
	case strings.HasPrefix(arg, "--format="), strings.HasPrefix(arg, "--pretty="):
		if signaturePlaceholder.MatchString(arg) {
			return "uses a %G placeholder, which runs gpg on the signatures of a pull request's commits"
		}
	}
	if outside(path) {
		return "names a path outside the working directory"
	}
	return ""
}

// signaturePlaceholder is git's %G placeholders, with the modifiers a
// placeholder takes: %GG, %+GG (a line feed if it isn't empty), %-GG
// (none if it is empty), % GG (a space).
var signaturePlaceholder = regexp.MustCompile(`%[-+ ]?G`)

// listSorted is a sorted copy of ss.
func listSorted(ss []string) []string {
	out := slices.Clone(ss)
	sort.Strings(out)
	return out
}
