package plugin

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// SettingError is a problem with one plugin setting's value.
type SettingError struct {
	Name    string
	Message string
}

func (e SettingError) Error() string { return e.Name + ": " + e.Message }

// CheckSetting validates v against s and returns its canonical Go value
// (string, bool or int). Whole-number float64 values (from JSON) are
// accepted for int settings.
func CheckSetting(s Setting, v any) (any, error) {
	switch s.Type {
	case "bool":
		b, ok := v.(bool)
		if !ok {
			return nil, SettingError{s.Name, "should be true or false"}
		}
		return b, nil
	case "int":
		switch n := v.(type) {
		case int:
			return n, nil
		case int64:
			if n < math.MinInt || n > math.MaxInt {
				return nil, SettingError{s.Name, "is out of range"}
			}
			return int(n), nil
		case float64:
			if math.IsNaN(n) || math.IsInf(n, 0) || math.Trunc(n) != n || n < math.MinInt || n > math.MaxInt {
				return nil, SettingError{s.Name, "should be a whole number"}
			}
			return int(n), nil
		default:
			return nil, SettingError{s.Name, "should be a whole number"}
		}
	case "string":
		str, ok := v.(string)
		if !ok {
			return nil, SettingError{s.Name, "should be text"}
		}
		if len(s.Values) > 0 && !slices.Contains(s.Values, str) {
			return nil, SettingError{s.Name, fmt.Sprintf("%q isn't one of %s", str, orList(s.Values))}
		}
		return str, nil
	default:
		return nil, SettingError{s.Name, fmt.Sprintf("unknown type %q", s.Type)}
	}
}

// ParseSetting parses raw text from a form input according to s.
func ParseSetting(s Setting, raw string) (any, error) {
	switch s.Type {
	case "bool":
		switch strings.ToLower(strings.TrimSpace(raw)) {
		case "true", "yes", "1":
			return true, nil
		case "false", "no", "0":
			return false, nil
		default:
			return nil, SettingError{s.Name, "should be true or false"}
		}
	case "int":
		n, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil {
			return nil, SettingError{s.Name, "should be a whole number"}
		}
		return n, nil
	case "string":
		return CheckSetting(s, raw)
	default:
		return nil, SettingError{s.Name, fmt.Sprintf("unknown type %q", s.Type)}
	}
}

// ValidateSettings checks every entry in values against schema and
// returns the canonical map. Unknown keys are rejected.
func ValidateSettings(schema []Setting, values map[string]any) (map[string]any, error) {
	byName := make(map[string]Setting, len(schema))
	for _, s := range schema {
		byName[s.Name] = s
	}
	out := make(map[string]any, len(values))
	for k, v := range values {
		s, ok := byName[k]
		if !ok {
			return nil, SettingError{k, "isn't a setting of this plugin"}
		}
		checked, err := CheckSetting(s, v)
		if err != nil {
			return nil, err
		}
		out[k] = checked
	}
	return out, nil
}

// ResolveSettings returns a value for every setting in schema: the
// stored value when present and valid, otherwise the setting's default
// or its type's zero value (or the first allowed value for a string
// enum without a default).
func ResolveSettings(schema []Setting, stored map[string]any) map[string]any {
	out := make(map[string]any, len(schema))
	for _, s := range schema {
		if stored != nil {
			if raw, ok := stored[s.Name]; ok {
				if v, err := CheckSetting(s, raw); err == nil {
					out[s.Name] = v
					continue
				}
			}
		}
		if s.Default != nil {
			if v, err := CheckSetting(s, s.Default); err == nil {
				out[s.Name] = v
				continue
			}
		}
		out[s.Name] = zeroSetting(s)
	}
	return out
}

func zeroSetting(s Setting) any {
	switch s.Type {
	case "bool":
		return false
	case "int":
		return 0
	default:
		if len(s.Values) > 0 {
			return s.Values[0]
		}
		return ""
	}
}

// FormatSetting formats a canonical setting value for display or input.
func FormatSetting(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		if math.Trunc(x) == x {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	case nil:
		return ""
	default:
		return fmt.Sprint(x)
	}
}
