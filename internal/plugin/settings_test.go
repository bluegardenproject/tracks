package plugin

import (
	"errors"
	"testing"
)

func TestCheckAndParseSetting(t *testing.T) {
	str := Setting{Name: "dir", Type: "string", Default: "docs"}
	enum := Setting{Name: "mode", Type: "string", Values: []string{"fast", "deep"}, Default: "fast"}
	flag := Setting{Name: "strict", Type: "bool", Default: true}
	num := Setting{Name: "limit", Type: "int", Default: 5}

	if v, err := CheckSetting(str, "adr"); err != nil || v != "adr" {
		t.Errorf("string: %v, %v", v, err)
	}
	if _, err := CheckSetting(str, 42); err == nil {
		t.Error("string accepted int")
	}
	if v, err := CheckSetting(enum, "deep"); err != nil || v != "deep" {
		t.Errorf("enum: %v, %v", v, err)
	}
	if _, err := CheckSetting(enum, "other"); err == nil {
		t.Error("enum accepted invalid value")
	}
	if v, err := CheckSetting(flag, false); err != nil || v != false {
		t.Errorf("bool: %v, %v", v, err)
	}
	if _, err := CheckSetting(flag, "true"); err == nil {
		t.Error("bool accepted string")
	}
	if v, err := CheckSetting(num, float64(12)); err != nil || v != 12 {
		t.Errorf("int from json float64: %v, %v", v, err)
	}
	if _, err := CheckSetting(num, 1.5); err == nil {
		t.Error("int accepted fractional float")
	}

	if v, err := ParseSetting(num, " 42 "); err != nil || v != 42 {
		t.Errorf("parse int: %v, %v", v, err)
	}
	if _, err := ParseSetting(num, "abc"); err == nil {
		t.Error("parse int accepted abc")
	}
	if v, err := ParseSetting(flag, "true"); err != nil || v != true {
		t.Errorf("parse bool: %v, %v", v, err)
	}
	if _, err := ParseSetting(flag, "maybe"); err == nil {
		t.Error("parse bool accepted maybe")
	}
}

func TestValidateAndResolveSettings(t *testing.T) {
	schema := []Setting{
		{Name: "dir", Type: "string", Default: "docs/adr"},
		{Name: "mode", Type: "string", Values: []string{"fast", "deep"}},
		{Name: "strict", Type: "bool", Default: true},
		{Name: "limit", Type: "int", Default: 10},
	}

	got, err := ValidateSettings(schema, map[string]any{"dir": "adrs", "limit": float64(3)})
	if err != nil {
		t.Fatal(err)
	}
	if got["dir"] != "adrs" || got["limit"] != 3 {
		t.Errorf("validated %+v", got)
	}
	if _, err := ValidateSettings(schema, map[string]any{"unknown": "x"}); err == nil {
		t.Error("accepted unknown setting")
	} else {
		var se SettingError
		if !errors.As(err, &se) || se.Name != "unknown" {
			t.Errorf("err = %v, want SettingError for unknown", err)
		}
	}

	resolved := ResolveSettings(schema, map[string]any{
		"dir":    "custom",
		"mode":   "invalid",  // ignored, falls back to first allowed value
		"limit":  float64(7), // JSON float64 -> int
		"legacy": "dropped",  // unknown key ignored
	})
	if resolved["dir"] != "custom" || resolved["mode"] != "fast" || resolved["strict"] != true || resolved["limit"] != 7 {
		t.Errorf("resolved = %+v", resolved)
	}
	if _, ok := resolved["legacy"]; ok {
		t.Errorf("resolved kept unknown key: %+v", resolved)
	}
}
