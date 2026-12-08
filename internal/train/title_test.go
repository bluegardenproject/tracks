package train

import (
	"strings"
	"testing"
)

func TestCheckTitle(t *testing.T) {
	for title, ok := range map[string]bool{
		"": true, "daily errors": true, "ABC-123 bug report": true, "日本語のタイトル": true,
		strings.Repeat("é", MaxTitle): true, " " + strings.Repeat("x", MaxTitle) + " ": true,
		strings.Repeat("x", MaxTitle+1): false, "two\nlines": false, "tab\there": false,
	} {
		if err := CheckTitle(title); (err == nil) != ok {
			t.Errorf("CheckTitle(%q) = %v, want ok %v", title, err, ok)
		}
	}
}

func TestSlug(t *testing.T) {
	for _, tc := range []struct {
		title string
		limit int
		want  string
	}{
		{"daily errors", 32, "daily-errors"},
		{"ABC-123 bug report", 32, "abc-123-bug-report"},
		{"  Daily   ERRORS!!  ", 32, "daily-errors"},
		{"a_b/c.d", 32, "a-b-c-d"},
		{"Café crème", 32, "caf-cr-me"},
		{"日本語", 32, ""},
		{"日本語 report", 32, "report"},
		{"", 32, ""},
		{"---", 32, ""},
		{"12345 bug", 32, "12345-bug"},
		{"investigate the daily errors of the swap flow", 32, "investigate-the-daily-errors-of"},
		{"abcdefghij klmnopqrstuvwxyz abcdefghij", 32, "abcdefghij-klmnopqrstuvwxyz"},
		{"abcdefghijklmnopqrstuvwxyz0123456789", 32, "abcdefghijklmnopqrstuvwxyz012345"},
		{"abcdefghijklmnopqrstuvwxyz012345 x", 32, "abcdefghijklmnopqrstuvwxyz012345"},
		{"aaaaaaaaaa-bbbbbbbbbb-cccccccccc-dd", 32, "aaaaaaaaaa-bbbbbbbbbb-cccccccccc"},
	} {
		got := Slug(tc.title, tc.limit)
		if got != tc.want {
			t.Errorf("Slug(%q, %d) = %q, want %q", tc.title, tc.limit, got, tc.want)
		}
		if len(got) > tc.limit || strings.HasPrefix(got, "-") || strings.HasSuffix(got, "-") {
			t.Errorf("Slug(%q) = %q is badly cut", tc.title, got)
		}
	}
}

func takenSet(handles ...string) func(string) bool {
	return func(h string) bool {
		for _, t := range handles {
			if t == h {
				return true
			}
		}
		return false
	}
}

func TestHandleFromTitle(t *testing.T) {
	long := "investigate the daily errors of the swap flow"
	for _, tc := range []struct {
		name, title string
		taken       []string
		want        string
	}{
		{"a title", "daily errors", nil, "daily-errors"},
		{"a ticket key", "ABC-123 bug report", nil, "abc-123-bug-report"},
		{"taken", "daily errors", []string{"daily-errors"}, "daily-errors-2"},
		{"taken twice", "Daily Errors", []string{"daily-errors", "daily-errors-2"}, "daily-errors-3"},
		{"a gap isn't filled before the next", "daily errors", []string{"daily-errors", "daily-errors-3"}, "daily-errors-2"},
		{"reserved", "Track", nil, "track-2"},
		{"reserved and taken", "user", []string{"user-2"}, "user-3"},
		{"long", long, nil, "investigate-the-daily-errors-of"},
		{"long and taken", long, []string{"investigate-the-daily-errors-of"}, "investigate-the-daily-errors-2"},
		{"no title", "", nil, "investigate-1"},
		{"no title, one taken", "", []string{"investigate-1"}, "investigate-2"},
		{"no title, a gap", "", []string{"investigate-1", "investigate-3"}, "investigate-2"},
		{"no slug", "日本語", []string{"investigate-1"}, "investigate-2"},
		{"starts with a digit", "12345 bug", nil, "investigate-12345-bug"},
		{"starts with a digit, taken", "12345 bug", []string{"investigate-12345-bug"}, "investigate-12345-bug-2"},
		{"starts with a digit, long", "12345 bug in the daily error report", nil, "investigate-12345-bug-in-the"},
		{"starts with a digit, one long word", strings.Repeat("9", 40), nil, "investigate-" + strings.Repeat("9", 20)},
		{"unrelated handles taken", "daily errors", []string{"reviewer-527192", "daily"}, "daily-errors"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := HandleFromTitle("investigate", tc.title, takenSet(tc.taken...))
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v; want %q", got, err, tc.want)
			}
			if CheckHandle(got) != nil {
				t.Errorf("%q isn't a handle", got)
			}
		})
	}
}

func TestHandleFromTitleFullLength(t *testing.T) {
	title := strings.Repeat("a", 32)
	taken := []string{title}
	for n := 2; n < 12; n++ {
		got, err := HandleFromTitle("investigate", title, takenSet(taken...))
		if err != nil || len(got) > 32 || CheckHandle(got) != nil {
			t.Fatalf("round %d: %q, %v", n, got, err)
		}
		taken = append(taken, got)
	}
	if got, _ := HandleFromTitle("investigate", title, takenSet(taken...)); got != strings.Repeat("a", 29)+"-12" {
		t.Errorf("the twelfth is %q", got)
	}
}

func TestHandleFromTitleErrors(t *testing.T) {
	if _, err := HandleFromTitle("Bad", "daily errors", takenSet()); err == nil {
		t.Error("a handle came from a bad prefix")
	}
	if _, err := HandleFromTitle("investigate", "daily errors", func(string) bool { return true }); err == nil {
		t.Error("a handle came though every one was taken")
	}
	if _, err := HandleFromTitle("investigate", "", func(string) bool { return true }); err == nil {
		t.Error("a handle came though every one was taken")
	}
}
