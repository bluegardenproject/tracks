package plugin

import (
	"encoding/json"
	"fmt"
)

// SchemaDraft and SchemaID identify the generated plugin.yaml JSON Schema.
const (
	SchemaDraft = "https://json-schema.org/draft/2020-12/schema"
	SchemaID    = "https://raw.githubusercontent.com/bluegardenproject/tracks/main/docs/plugin.schema.json"
)

// Schema returns the Draft 2020-12 JSON Schema for plugin.yaml, built
// from the package's validation rules.
func Schema() ([]byte, error) {
	s := map[string]any{
		"$schema": SchemaDraft,
		"$id":     SchemaID,
		"title":   "Tracks plugin manifest",
		"description": "Schema for a Tracks plugin's plugin.yaml manifest. " +
			"Structural, enum and pattern rules are checked here; run `tracks plugin check` for rules JSON Schema cannot express " +
			"(referenced files exist and stay inside the plugin's folder with symlinks followed, a component's defaults.engine is among the plugin's engines, " +
			"a setting's description needs protocol 1.2 or later and a display_name 1.3 or later, neither is blank, requires_mcp's server and tools form needs protocol 1.4 or later and a server is listed once, a train's git needs protocol 1.5 or later and permissions: read, a setting's default is in its values list, setting and component names are unique, and a track's trains name reviewer or a train in the same plugin).",
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"protocol", "name", "components"},
		"properties": map[string]any{
			"protocol": map[string]any{
				"description": fmt.Sprintf("Protocol version (major or major.minor). Major must be %d; a newer minor warns.", ProtocolMajor),
				"anyOf": []any{
					map[string]any{
						"type":             "number",
						"minimum":          ProtocolMajor,
						"exclusiveMaximum": ProtocolMajor + 1,
					},
					map[string]any{
						"type":    "string",
						"pattern": fmt.Sprintf(`^%d(\.[0-9]+)?$`, ProtocolMajor),
					},
				},
			},
			"name": map[string]any{
				"description": fmt.Sprintf("Plugin name: up to %d lowercase letters, digits and dashes, starting with a letter or digit.", maxName),
				"type":        "string",
				"minLength":   1,
				"maxLength":   maxName,
				"pattern":     nameRE.String(),
			},
			"display_name": map[string]any{
				"description": fmt.Sprintf("How people see the plugin, one line of plain text (protocol %d.%d or later); up to %d characters, any case and spaces, no line breaks or control characters. Without it, the name.", ProtocolMajor, displayNameMinor, MaxDisplayName),
				"type":        "string",
				"maxLength":   MaxDisplayName,
				"pattern":     `^[^\x00-\x1f\x7f-\x9f]*$`,
			},
			"engines": map[string]any{
				"description": "Engines this plugin supports; omitted means all supported engines.",
				"type":        "array",
				"uniqueItems": true,
				"items": map[string]any{
					"type": "string",
					"enum": Engines,
				},
			},
			"settings": map[string]any{
				"description": "Plugin settings drawn in the Plugins tab.",
				"type":        "array",
				"items":       map[string]any{"$ref": "#/$defs/setting"},
			},
			"components": map[string]any{
				"description": "Trains and track types this plugin provides.",
				"type":        "array",
				"minItems":    1,
				"items":       map[string]any{"$ref": "#/$defs/component"},
			},
		},
		"$defs": map[string]any{
			"componentName": map[string]any{
				"description": fmt.Sprintf("Component name: up to %d lowercase letters, digits and dashes, not one of Tracks' reserved names.", maxName),
				"type":        "string",
				"minLength":   1,
				"maxLength":   maxName,
				"pattern":     nameRE.String(),
				"not": map[string]any{
					"enum": reserved,
				},
			},
			"relativePath": map[string]any{
				"description": "Relative path inside the plugin's folder (e.g. briefs/main.md). Full path containment and file existence are checked by `tracks plugin check`.",
				"type":        "string",
				"minLength":   1,
				"pattern":     `^[^/\\][^\\]*$`,
				"not": map[string]any{
					"anyOf": []any{
						map[string]any{"enum": []string{".", ".."}},
						map[string]any{"pattern": `^\.\./`},
					},
				},
			},
			"defaults": map[string]any{
				"description":          "Default engine and model for a component.",
				"type":                 "object",
				"additionalProperties": false,
				"properties": map[string]any{
					"engine": map[string]any{
						"description": "Default engine; must also be among the plugin's engines when engines is set.",
						"type":        "string",
						"enum":        Engines,
					},
					"model": map[string]any{
						"description": "Default model name for the engine.",
						"type":        "string",
					},
				},
			},
			"relay": map[string]any{
				"description":          "What a train does on its track's relay.",
				"type":                 "object",
				"additionalProperties": false,
				"properties": map[string]any{
					"sends": map[string]any{
						"description": "Relay message kinds this train may send.",
						"type":        "array",
						"items": map[string]any{
							"type": "string",
							"enum": Sends,
						},
					},
					"reads": map[string]any{
						"description": "Whether this train reads messages addressed to it on the relay.",
						"type":        "boolean",
					},
					"subscribes": map[string]any{
						"description": "Event names this train subscribes to (e.g. github.ci_failed).",
						"type":        "array",
						"items": map[string]any{
							"type":    "string",
							"pattern": eventRE.String(),
						},
					},
				},
			},
			"setting": map[string]any{
				"description":          "One plugin setting drawn in the Plugins tab.",
				"type":                 "object",
				"additionalProperties": false,
				"required":             []string{"name", "type"},
				"properties": map[string]any{
					"name": map[string]any{
						"description": "Setting name: lowercase letters, digits and underscores, starting with a letter.",
						"type":        "string",
						"pattern":     settingRE.String(),
					},
					"type": map[string]any{
						"description": "Setting value type.",
						"type":        "string",
						"enum":        SettingTypes,
					},
					"values": map[string]any{
						"description": "Allowed values for a string setting.",
						"type":        "array",
						"uniqueItems": true,
						"items":       map[string]any{"type": "string"},
					},
					"default": map[string]any{
						"description": "Default value; must fit the setting's type and, when values is set, be one of them.",
						"type":        []string{"string", "boolean", "integer"},
					},
					"description": map[string]any{
						"description": fmt.Sprintf("One line of plain text shown under the setting in the Plugins tab (protocol %d.%d or later); up to %d characters, no line breaks or control characters.", ProtocolMajor, descriptionMinor, maxDescription),
						"type":        "string",
						"maxLength":   maxDescription,
						"pattern":     `^[^\x00-\x1f\x7f-\x9f]*$`,
					},
				},
				"allOf": []any{
					map[string]any{
						"if": map[string]any{
							"properties": map[string]any{"type": map[string]any{"const": "string"}},
							"required":   []string{"type"},
						},
						"then": map[string]any{
							"properties": map[string]any{"default": map[string]any{"type": "string"}},
						},
					},
					map[string]any{
						"if": map[string]any{
							"properties": map[string]any{"type": map[string]any{"const": "bool"}},
							"required":   []string{"type"},
						},
						"then": map[string]any{
							"properties": map[string]any{"default": map[string]any{"type": "boolean"}},
							"not": map[string]any{
								"properties": map[string]any{"values": map[string]any{"minItems": 1}},
								"required":   []string{"values"},
							},
						},
					},
					map[string]any{
						"if": map[string]any{
							"properties": map[string]any{"type": map[string]any{"const": "int"}},
							"required":   []string{"type"},
						},
						"then": map[string]any{
							"properties": map[string]any{"default": map[string]any{"type": "integer"}},
							"not": map[string]any{
								"properties": map[string]any{"values": map[string]any{"minItems": 1}},
								"required":   []string{"values"},
							},
						},
					},
				},
			},
			"component": map[string]any{
				"description": "A track type or a train provided by this plugin.",
				"oneOf": []any{
					map[string]any{"$ref": "#/$defs/trackComponent"},
					map[string]any{"$ref": "#/$defs/trainComponent"},
				},
			},
			"trackComponent": map[string]any{
				"description":          "A track type extending a built-in base.",
				"type":                 "object",
				"additionalProperties": false,
				"required":             []string{"kind", "name", "base", "brief"},
				"properties": map[string]any{
					"kind": map[string]any{
						"const": Track,
					},
					"name": map[string]any{"$ref": "#/$defs/componentName"},
					"base": map[string]any{
						"description": "Built-in track kind this track type extends.",
						"type":        "string",
						"enum":        Bases,
					},
					"brief": map[string]any{"$ref": "#/$defs/relativePath"},
					"context": map[string]any{
						"description": "Context provider paths inside the plugin's folder.",
						"type":        "array",
						"items":       map[string]any{"$ref": "#/$defs/relativePath"},
					},
					"trains": map[string]any{
						"description": "Trains suggested to this track's agent (reviewer or a train of this plugin).",
						"type":        "array",
						"items":       map[string]any{"type": "string", "minLength": 1},
					},
					"actions": map[string]any{
						"description": "Footer action buttons for this track type.",
						"type":        "array",
						"items":       map[string]any{"type": "string", "pattern": `\S`},
					},
					"defaults": map[string]any{"$ref": "#/$defs/defaults"},
				},
			},
			"trainComponent": map[string]any{
				"description":          "A train agent a track can start.",
				"type":                 "object",
				"additionalProperties": false,
				"required":             []string{"kind", "name", "lifecycle", "permissions", "brief"},
				"properties": map[string]any{
					"kind": map[string]any{
						"const": Train,
					},
					"name": map[string]any{"$ref": "#/$defs/componentName"},
					"lifecycle": map[string]any{
						"description": "How Tracks runs this train.",
						"type":        "string",
						"enum":        Lifecycles,
					},
					"permissions": map[string]any{
						"description": "Permissions this train asks for.",
						"type":        "string",
						"enum":        Permissions,
					},
					"git": map[string]any{
						"description": fmt.Sprintf("Read-only git for a train with permissions: read (protocol %d.%d or later). read: a fixed list of git commands that only read; pr: also GitHub's pull request reads through the user's gh login.", ProtocolMajor, gitMinor),
						"type":        "string",
						"enum":        GitLevels,
					},
					"brief": map[string]any{"$ref": "#/$defs/relativePath"},
					"context": map[string]any{
						"description": "Context provider paths inside the plugin's folder.",
						"type":        "array",
						"items":       map[string]any{"$ref": "#/$defs/relativePath"},
					},
					"hosts": map[string]any{
						"description": "Host names this train may reach (e.g. api.example.com or *.example.com).",
						"type":        "array",
						"items": map[string]any{
							"type":    "string",
							"pattern": hostRE.String(),
						},
					},
					"mcp": map[string]any{
						"description": "MCP server paths shipped by this plugin.",
						"type":        "array",
						"items":       map[string]any{"$ref": "#/$defs/relativePath"},
					},
					"requires_mcp": map[string]any{
						"description": "User-configured MCP servers or claude.ai connectors this train requires, by the name Claude Code lists. An entry is the name, or the name with the tools of it the train may use (protocol 1.4 or later); the server's other tools are refused.",
						"type":        "array",
						"items": map[string]any{
							"oneOf": []any{
								map[string]any{
									"type":      "string",
									"maxLength": maxServerName,
									"pattern":   serverRE.String(),
								},
								map[string]any{
									"type":                 "object",
									"additionalProperties": false,
									"required":             []string{"server"},
									"properties": map[string]any{
										"server": map[string]any{
											"type":      "string",
											"maxLength": maxServerName,
											"pattern":   serverRE.String(),
										},
										"tools": map[string]any{
											"description": "The tools of the server the train may use, as the server lists them; no wildcards.",
											"type":        "array",
											"minItems":    1,
											"uniqueItems": true,
											"items": map[string]any{
												"type":      "string",
												"maxLength": maxServerName,
												"pattern":   toolRE.String(),
											},
										},
									},
								},
							},
						},
					},
					"relay":    map[string]any{"$ref": "#/$defs/relay"},
					"defaults": map[string]any{"$ref": "#/$defs/defaults"},
				},
			},
		},
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}
