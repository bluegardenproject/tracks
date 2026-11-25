package check

import (
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestValidName(t *testing.T) {
	for _, c := range []struct {
		name string
		want bool
	}{
		{"test", true},
		{"lint-ts", true},
		{"e2e", true},
		{"9", true},
		{strings.Repeat("a", MaxName), true},
		{strings.Repeat("a", MaxName+1), false},
		{"", false},
		{"-x", false},
		{"Test", false},
		{"unit_test", false},
		{"unit test", false},
		{"a/b", false},
		{"tést", false},
	} {
		if got := ValidName(c.name); got != c.want {
			t.Errorf("ValidName(%q) = %v; want %v", c.name, got, c.want)
		}
	}
}

func TestValidateCommand(t *testing.T) {
	for _, c := range []struct {
		command string
		quoted  bool
	}{
		{"pnpm test", false},
		{"pnpm test {args}", false},
		{"go test ./... -run {args}", false},
		{"pnpm test --filter={args}", false},
		{"echo 'it''s' && pnpm test {args}", false},
		{`echo "a \" b" {args}`, false},
		{`pnpm test '{args}'`, true},
		{`pnpm test "{args}"`, true},
		{`sh -c "pnpm test {args}"`, true},
		{`pnpm test "--filter={args}"`, true},
		{`pnpm test \{args}`, true},
		{`pnpm test {args} '{args}'`, true},
		{`pnpm test 'unclosed {args}`, true},
		{`pnpm test "a\"{args}"`, true},
		{"echo `cat {args}`", true},
		{"echo `date` {args}", false},
		{"echo $(cat {args})", false},
		{`echo "$(echo "{args}")"`, true},
		{`out="$(pnpm test {args})"`, true},
		{`echo "$(date)" {args}`, false},
		{`echo $(echo "a)" ) {args}`, false},
		{`echo $( (cd x && ls) ) {args}`, false},
		{`echo $((1 + 2)) {args}`, false},
		{`echo "$(echo ')')" {args}`, false},
	} {
		err := ValidateCommand(c.command)
		if quoted := errors.Is(err, ErrQuotedArgs); quoted != c.quoted || (err != nil && !quoted) {
			t.Errorf("ValidateCommand(%q) = %v; want quoted %v", c.command, err, c.quoted)
		}
	}
}

func TestExpand(t *testing.T) {
	test := Check{Name: "test", Command: "pnpm test {args}"}
	lint := Check{Name: "lint", Command: "pnpm lint && pnpm tsc"}
	for _, c := range []struct {
		check   Check
		args    []string
		want    string
		problem string
	}{
		{test, nil, "pnpm test ", ""},
		{test, []string{"src/a.test.ts"}, "pnpm test 'src/a.test.ts'", ""},
		{test, []string{"a b", "it's"}, `pnpm test 'a b' 'it'\''s'`, ""},
		{test, []string{"; rm -rf ~"}, "pnpm test '; rm -rf ~'", ""},
		{test, []string{"$(id)", "`id`"}, "pnpm test '$(id)' '`id`'", ""},
		{Check{Name: "two", Command: "a {args} && b {args}"}, []string{"x"}, "a 'x' && b 'x'", ""},
		{lint, nil, "pnpm lint && pnpm tsc", ""},
		{lint, []string{"x"}, "", "takes no arguments"},
		{Check{Name: "q", Command: "pnpm test '{args}'"}, []string{"x"}, "", "inside quotes"},
		{test, []string{"a\x00b"}, "", "isn't text"},
		{test, []string{strings.Repeat("a", MaxArgs+1)}, "", "over"},
	} {
		got, err := Expand(c.check, c.args)
		switch {
		case c.problem != "" && (err == nil || !strings.Contains(err.Error(), c.problem)):
			t.Errorf("Expand(%q, %q) = %q, %v; want a problem with %q", c.check.Command, c.args, got, err, c.problem)
		case c.problem == "" && (err != nil || got != c.want):
			t.Errorf("Expand(%q, %q) = %q, %v; want %q", c.check.Command, c.args, got, err, c.want)
		}
	}
}

// TestExpandedArgsStayWords runs expanded commands in a real shell: each
// argument arrives as one word, whatever it holds.
func TestExpandedArgsStayWords(t *testing.T) {
	args := []string{"plain", "two words", "it's", `"dq"`, "$HOME", "`id`", "$(id)", "a;b", "a|b", "*", "\n", "", "\\"}
	command, err := Expand(Check{Name: "t", Command: `printf '%s\0' {args}`}, args)
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("sh", "-c", command).Output()
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	if !slices.Equal(got, args) {
		t.Errorf("the shell got %q; want %q", got, args)
	}
}

func TestTakesArgsAndFind(t *testing.T) {
	checks := []Check{{"lint", "pnpm lint"}, {"test", "pnpm test {args}"}}
	if c, ok := Find(checks, "test"); !ok || !TakesArgs(c.Command) {
		t.Errorf("Find(test) = %+v, %v; want the test check, which takes arguments", c, ok)
	}
	if c, ok := Find(checks, "lint"); !ok || TakesArgs(c.Command) {
		t.Errorf("Find(lint) = %+v, %v; want the lint check, which takes none", c, ok)
	}
	if _, ok := Find(checks, "e2e"); ok {
		t.Error("Find(e2e) found one")
	}
}

func TestTail(t *testing.T) {
	for _, c := range []struct {
		name    string
		out     string
		n       int
		partial bool
		want    []string
	}{
		{"empty", "", 3, false, nil},
		{"short", "a\nb\n", 3, false, []string{"a", "b"}},
		{"last n", "a\nb\nc\nd\n", 2, false, []string{"c", "d"}},
		{"no newline at the end", "a\nb", 5, false, []string{"a", "b"}},
		{"colours", "\x1b[31mFAIL\x1b[0m x\n\x1b]0;title\x07ok\n", 5, false, []string{"FAIL x", "ok"}},
		{"dcs apc c1 and unterminated", "\x1bP1+q\x1b\\a\n\x1b_Gi=1\x1b\\b\n\x9b31mc\x9b0m\n\x1b]0;forever\nd\n", 5, false, []string{"a", "b", "c", "", "d"}},
		{"escapes only", "\x1b[31m\x1b[0m", 5, false, nil},
		{"redrawn", "10%\r50%\r100%\ndone\r\n", 5, false, []string{"100%", "done"}},
		{"partial first line", "ial line\nb\nc\n", 5, true, []string{"b", "c"}},
		{"trailing spaces", "a  \n", 5, false, []string{"a"}},
	} {
		if got := Tail([]byte(c.out), c.n, c.partial); !slices.Equal(got, c.want) {
			t.Errorf("%s: Tail = %q; want %q", c.name, got, c.want)
		}
	}
}
