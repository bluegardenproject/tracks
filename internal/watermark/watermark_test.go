package watermark

import "testing"

func TestStampAndHas(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
		has  bool
	}{
		{"plain", "Fixed in the latest push.", "Fixed in the latest push.\n\n" + Marker, true},
		{"trailing whitespace", "Fixed.\n\n  \t\r\n", "Fixed.\n\n" + Marker, true},
		{"multiline", "Line 1\n\nLine 2\n", "Line 1\n\nLine 2\n\n" + Marker, true},
		{"already stamped", "Fixed.\n\n" + Marker + "\n", "Fixed.\n\n" + Marker, true},
		{"inline marker", "Note " + Marker + " here", "Note " + Marker + " here", true},
		{"empty", "", "", false},
		{"blank", "   \n\t\r\n ", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Stamp(tc.in)
			if got != tc.want {
				t.Errorf("Stamp(%q) = %q, want %q", tc.in, got, tc.want)
			}
			if Has(got) != tc.has {
				t.Errorf("Has(%q) = %v, want %v", got, Has(got), tc.has)
			}
			// Stamping again is idempotent.
			if again := Stamp(got); again != got {
				t.Errorf("Stamp(Stamp(%q)) = %q, want %q", tc.in, again, got)
			}
		})
	}
}
