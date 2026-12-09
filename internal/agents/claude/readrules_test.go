package claude

import (
	"slices"
	"strings"
	"testing"
)

func TestReadRules(t *testing.T) {
	got, err := ReadRules("/plugins/datadog", "/plugins/my plugin (v2)/", "/plugins/datadog")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Read(//plugins/datadog/**)", "Read(//plugins/my plugin (v2)/**)"}
	if !slices.Equal(got, want) {
		t.Errorf("ReadRules = %q, want %q", got, want)
	}
	for _, r := range got {
		if strings.Contains(r, "Edit") || strings.Contains(r, "Write") {
			t.Errorf("rule %q isn't read only", r)
		}
	}
}

func TestReadRulesRefuses(t *testing.T) {
	for _, dir := range []string{"plugins/datadog", "/", "/plugins/a*b", "/plugins/a?b", "/plugins/[x]", "/plugins/a\\b", "/plugins/a\nb"} {
		if rules, err := ReadRules(dir); err == nil {
			t.Errorf("ReadRules(%q) = %q, want an error", dir, rules)
		}
	}
}
