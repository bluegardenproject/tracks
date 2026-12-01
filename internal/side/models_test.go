package side

import (
	"strings"
	"testing"
)

func TestChoose(t *testing.T) {
	def := Model{"claude", "sonnet"}
	haiku, cursor := Model{"claude", "haiku"}, Model{"cursor", "gpt-5"}
	tests := []struct {
		name    string
		allowed []Model
		asked   *Model
		want    Model
		refused []string // what the refusal names
	}{
		{name: "nothing asked", allowed: []Model{haiku}, want: def},
		{name: "nothing asked, nothing allowed", want: def},
		{name: "the default asked for", asked: &def, want: def},
		{name: "an allowed one", allowed: []Model{haiku, cursor}, asked: &cursor, want: cursor},
		{name: "an allowed engine default", allowed: []Model{{"claude", ""}}, asked: &Model{"claude", ""}, want: Model{"claude", ""}},
		{
			name: "outside the list", allowed: []Model{haiku}, asked: &cursor,
			refused: []string{"--engine cursor --model gpt-5", "--engine claude --model sonnet (the default)", "--engine claude --model haiku", "tracks side models"},
		},
		{
			name: "the list repeats the default", allowed: []Model{def, haiku}, asked: &cursor,
			refused: []string{"--engine claude --model haiku"},
		},
		{
			name: "a list of the default alone", allowed: []Model{def}, asked: &haiku,
			refused: []string{"hasn't allowed other models"},
		},
		{
			name: "an empty list", asked: &haiku,
			refused: []string{"--engine claude --model haiku", "hasn't allowed other models", "Leave out --engine and --model"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Choose(def, tt.allowed, tt.asked)
			if tt.refused == nil {
				if err != nil || got != tt.want {
					t.Fatalf("Choose = %+v, %v, want %+v", got, err, tt.want)
				}
				return
			}
			if err == nil {
				t.Fatalf("Choose = %+v, want a refusal", got)
			}
			for _, want := range tt.refused {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("refusal %q lacks %q", err, want)
				}
			}
			if tt.name == "the list repeats the default" && strings.Count(err.Error(), "--engine claude --model sonnet") != 1 {
				t.Errorf("the default is named twice: %q", err)
			}
		})
	}
}

func TestOffered(t *testing.T) {
	listed := []string{"opus", "sonnet"}
	tests := []struct {
		name   string
		listed []string
		known  bool
		model  string
		want   bool
	}{
		{"listed", listed, true, "sonnet", true},
		{"not listed", listed, true, "haiku", false},
		{"the engine's own", listed, true, "", true},
		{"an engine that can't list", nil, false, "haiku", true},
		{"a list that came back empty", nil, true, "haiku", false},
	}
	for _, tt := range tests {
		if got := Offered(tt.listed, tt.known, tt.model); got != tt.want {
			t.Errorf("%s: Offered = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestModelsText(t *testing.T) {
	def := Model{"claude", "sonnet"}
	got := Models(def, []Model{def, {"claude", "haiku"}, {"cursor", ""}})
	want := "A side track runs on --engine claude --model sonnet unless you choose another.\n" +
		"You may choose:\n  --engine claude --model haiku\n  --engine cursor"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	got = Models(def, nil)
	if !strings.Contains(got, "you can't choose one") || strings.Contains(got, "You may choose") {
		t.Errorf("no list: %q", got)
	}
}

func TestSwitchedOffNotice(t *testing.T) {
	got := SwitchedOff("relay-store", "side-000123", Model{"claude", "haiku"}, Model{"claude", "sonnet"})
	for _, want := range []string{"relay-store", "@side-000123", "--engine claude --model sonnet", "--engine claude --model haiku", "isn't offered any more"} {
		if !strings.Contains(got, want) {
			t.Errorf("notice %q lacks %q", got, want)
		}
	}
}
