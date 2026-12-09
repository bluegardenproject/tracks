package gitgate

import (
	"errors"
	"fmt"
	"strings"
)

// word is one argument of the command and where it stands in it.
type word struct {
	text       string
	start, end int
}

// refused names what the shell would do with a character the gate
// doesn't let through unquoted.
var refused = map[byte]string{
	';': "a command separator", '&': "a background or && operator", '|': "a pipe",
	'<': "a redirect", '>': "a redirect", '(': "a subshell", ')': "a subshell",
	'{': "brace expansion", '}': "brace expansion", '$': "an expansion", '`': "a command substitution",
	'\\': "an escape", '!': "history expansion", '#': "a comment", '*': "a glob", '?': "a glob",
	'[': "a glob", ']': "a glob", '"': "double quotes, which expand", '^': "a pattern in some shells",
	'\n': "a line break", '\r': "a line break", '\t': "a tab",
}

// plain is what a word may hold unquoted: nothing a shell would treat
// as more than a letter. ~ and = have rules of their own, below.
func plain(c byte) bool {
	switch {
	case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		return true
	}
	return strings.IndexByte("_./:@%+=,~-", c) >= 0
}

func wordChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

// tokenize splits command into words the way a shell would, or says why
// it can't be sure how: it reads only words made of plain characters
// and single-quoted text, separated by spaces.
func tokenize(command string) ([]word, error) {
	switch {
	case strings.TrimSpace(command) == "":
		return nil, errors.New("the command is empty")
	case len(command) > MaxCommand:
		return nil, fmt.Errorf("the command is %d bytes; the limit is %d", len(command), MaxCommand)
	}
	var words []word
	for i := 0; i < len(command); {
		if command[i] == ' ' {
			i++
			continue
		}
		w := word{start: i}
		var text strings.Builder
		for i < len(command) && command[i] != ' ' {
			c := command[i]
			if c == '\'' {
				n := strings.IndexByte(command[i+1:], '\'')
				if n < 0 {
					return nil, errors.New("a single quote is never closed")
				}
				quoted := command[i+1 : i+1+n]
				for j := 0; j < len(quoted); j++ {
					if quoted[j] < 0x20 || quoted[j] == 0x7f {
						return nil, errors.New("a quoted word holds a control character or a line break")
					}
				}
				text.WriteString(quoted)
				i += n + 2
				continue
			}
			if what, ok := refused[c]; ok {
				return nil, fmt.Errorf("%q is %s, which the shell would act on before git sees it", c, what)
			}
			if !plain(c) {
				return nil, fmt.Errorf("%q can't stand unquoted", c)
			}
			if c == '=' && text.Len() == 0 {
				return nil, errors.New("a word can't start with = (some shells expand it to a command's path, even after an empty quote)")
			}
			if c == '~' && (text.Len() == 0 || !wordChar(text.String()[text.Len()-1])) {
				return nil, errors.New("~ is expanded to a home folder here; quote the word, as in '@~2'")
			}
			text.WriteByte(c)
			i++
		}
		w.text, w.end = text.String(), i
		words = append(words, w)
	}
	return words, nil
}
