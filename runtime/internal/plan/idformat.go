package plan

import "regexp"

// The id formats the compiler trusts (ruling A), each as the text the worker's schema library accepts for it.
var (
	uuidFormat = regexp.MustCompile(`^([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-8][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-` +
		`[0-9a-fA-F]{12}|00000000-0000-0000-0000-000000000000|ffffffff-ffff-ffff-ffff-ffffffffffff)$`)
	guidFormat   = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	cuidFormat   = regexp.MustCompile(`^[cC][0-9a-z]{6,}$`)
	cuid2Format  = regexp.MustCompile(`^[0-9a-z]+$`)
	ulidFormat   = regexp.MustCompile(`^[0-7][0-9A-HJKMNP-TV-Za-hjkmnp-tv-z]{25}$`)
	nanoidFormat = regexp.MustCompile(`^[a-zA-Z0-9_-]{21}$`)
	ksuidFormat  = regexp.MustCompile(`^[A-Za-z0-9]{27}$`)
	xidFormat    = regexp.MustCompile(`^[0-9a-vA-V]{20}$`)
)

func idFormat(name string) *regexp.Regexp {
	switch name {
	case "uuid":
		return uuidFormat
	case "guid":
		return guidFormat
	case "cuid":
		return cuidFormat
	case "cuid2":
		return cuid2Format
	case "ulid":
		return ulidFormat
	case "nanoid":
		return nanoidFormat
	case "ksuid":
		return ksuidFormat
	case "xid":
		return xidFormat
	default:
		return nil
	}
}

// ownHolds reports whether a value meets the declared formats of a node and of the schemas it holds values in, other
// than its named properties. Text under a format that is not a known id format fails closed.
func ownHolds(node map[string]any, value any) bool {
	if !formatHolds(node, value) {
		return false
	}
	if schema, ok := node["items"].(map[string]any); ok && !itemsHold(schema, value) {
		return false
	}
	if schema, ok := node["additionalProperties"].(map[string]any); ok && !extrasHold(schema, node, value) {
		return false
	}
	return allHold(node, value) && someHolds(node, "anyOf", value) && someHolds(node, "oneOf", value)
}

func formatHolds(node map[string]any, value any) bool {
	format, declared := node["format"]
	if !declared {
		return true
	}
	text, ok := value.(string)
	if !ok {
		return true
	}
	name, _ := format.(string)
	rule := idFormat(name)
	return rule != nil && rule.MatchString(text)
}

func itemsHold(schema map[string]any, value any) bool {
	items, _ := value.([]any)
	for _, item := range items {
		if !valueHolds(schema, item) {
			return false
		}
	}
	return true
}

func extrasHold(schema, node map[string]any, value any) bool {
	fields, _ := value.(map[string]any)
	named, _ := node["properties"].(map[string]any)
	for name, field := range fields {
		if _, skip := named[name]; !skip && !valueHolds(schema, field) {
			return false
		}
	}
	return true
}

func allHold(node map[string]any, value any) bool {
	list, _ := node["allOf"].([]any)
	for _, entry := range list {
		if schema, ok := entry.(map[string]any); ok && !valueHolds(schema, value) {
			return false
		}
	}
	return true
}

func someHolds(node map[string]any, key string, value any) bool {
	list, ok := node[key].([]any)
	if !ok {
		return true
	}
	for _, entry := range list {
		if schema, ok := entry.(map[string]any); ok && kindHolds(schema, value) && valueHolds(schema, value) {
			return true
		}
	}
	return false
}

// valueHolds reports whether a value meets every declared format the node holds, its named properties included.
func valueHolds(node map[string]any, value any) bool {
	if !ownHolds(node, value) {
		return false
	}
	properties, _ := node["properties"].(map[string]any)
	fields, _ := value.(map[string]any)
	for name, schema := range properties {
		if field, ok := schema.(map[string]any); ok && !valueHolds(field, fields[name]) {
			return false
		}
	}
	return true
}

// kindHolds reports whether a value is of a kind the node declares, so a choice is judged by the branch it fits.
func kindHolds(node map[string]any, value any) bool {
	declared, present := node["type"]
	if !present {
		return true
	}
	kinds, _ := declared.([]any)
	if name, ok := declared.(string); ok {
		kinds = []any{name}
	}
	for _, kind := range kinds {
		if kind == kindOf(value) || (kind == "integer" && kindOf(value) == "number") {
			return true
		}
	}
	return false
}

func kindOf(value any) string {
	switch value.(type) {
	case nil:
		return "null"
	case string:
		return "string"
	case bool:
		return "boolean"
	case map[string]any:
		return "object"
	case []any:
		return "array"
	default:
		return "number"
	}
}
