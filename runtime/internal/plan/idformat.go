package plan

import "regexp"

// idFormats holds each id format the compiler trusts (ruling A) to the text the worker's schema library accepts for it.
var idFormats = map[string]*regexp.Regexp{
	"uuid": regexp.MustCompile(`^([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-8][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-` +
		`[0-9a-fA-F]{12}|00000000-0000-0000-0000-000000000000|ffffffff-ffff-ffff-ffff-ffffffffffff)$`),
	"guid":   regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`),
	"cuid":   regexp.MustCompile(`^[cC][0-9a-z]{6,}$`),
	"cuid2":  regexp.MustCompile(`^[0-9a-z]+$`),
	"ulid":   regexp.MustCompile(`^[0-7][0-9A-HJKMNP-TV-Za-hjkmnp-tv-z]{25}$`),
	"nanoid": regexp.MustCompile(`^[a-zA-Z0-9_-]{21}$`),
	"ksuid":  regexp.MustCompile(`^[A-Za-z0-9]{27}$`),
	"xid":    regexp.MustCompile(`^[0-9a-vA-V]{20}$`),
}

var inner = []string{"items", "additionalProperties"}

// ownHolds reports whether a value meets the declared formats of a node and of the schemas it holds values in, other
// than its named properties. Text under a format that is not a known id format fails closed.
func ownHolds(node map[string]any, value any) bool {
	if format, declared := node["format"]; declared {
		if text, ok := value.(string); ok {
			name, _ := format.(string)
			if rule, known := idFormats[name]; !known || !rule.MatchString(text) {
				return false
			}
		}
	}
	for _, key := range inner {
		if schema, ok := node[key].(map[string]any); ok && !eachHolds(schema, node, value, key == "items") {
			return false
		}
	}
	return branchesHold(node, value)
}

func eachHolds(schema, node map[string]any, value any, list bool) bool {
	if items, ok := value.([]any); ok && list {
		for _, item := range items {
			if !valueHolds(schema, item) {
				return false
			}
		}
	}
	if fields, ok := value.(map[string]any); ok && !list {
		named, _ := node["properties"].(map[string]any)
		for name, field := range fields {
			if _, skip := named[name]; !skip && !valueHolds(schema, field) {
				return false
			}
		}
	}
	return true
}

func branchesHold(node map[string]any, value any) bool {
	if list, ok := node["allOf"].([]any); ok {
		for _, entry := range list {
			if schema, ok := entry.(map[string]any); ok && !valueHolds(schema, value) {
				return false
			}
		}
	}
	for _, key := range []string{"anyOf", "oneOf"} {
		list, ok := node[key].([]any)
		if !ok {
			continue
		}
		held := false
		for _, entry := range list {
			if schema, ok := entry.(map[string]any); ok && kindHolds(schema, value) && valueHolds(schema, value) {
				held = true
			}
		}
		if !held {
			return false
		}
	}
	return true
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
