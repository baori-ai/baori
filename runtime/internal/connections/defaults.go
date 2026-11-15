package connections

import (
	"encoding/json"
	"maps"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/plan"
)

// Defaults fills each field a tool's input schema gives a default and the input leaves out, inside every object and
// list the input gives, so an add-comment with no public flag is sent as an internal note.
func Defaults(input json.RawMessage, given map[string]any) map[string]any {
	var described map[string]any
	_ = json.Unmarshal(input, &described)
	return defaulted(described, given)
}

func defaulted(schema, given map[string]any) map[string]any {
	properties, _ := schema["properties"].(map[string]any)
	filled := maps.Clone(given)
	for name, raw := range properties {
		property, _ := raw.(map[string]any)
		value, present := filled[name]
		if fallback, ok := property["default"]; ok && !present {
			filled[name] = fallback
		}
		if inner, ok := value.(map[string]any); ok && present {
			filled[name] = defaulted(property, inner)
		}
		if list, ok := value.([]any); ok && present {
			filled[name] = defaultedItems(property, list)
		}
	}
	return filled
}

// defaultedItems fills the defaults of each object in a list, as a search's one filter gets its fixed property name
// and operator.
func defaultedItems(schema map[string]any, list []any) []any {
	item, _ := schema["items"].(map[string]any)
	filled := slices.Clone(list)
	for at, value := range filled {
		if inner, ok := value.(map[string]any); ok {
			filled[at] = defaulted(item, inner)
		}
	}
	return filled
}

// writeOf gives the input schema of the package write a step calls, the one kind whose defaults the guard fills.
func (t *Tools) writeOf(s *plan.Step) (map[string]any, bool) {
	if s == nil {
		return nil, false
	}
	tool, ok := t.Find(s.Tool)
	if !ok || tool.Source != SourcePackage || tool.Access != plan.AccessWrite {
		return nil, false
	}
	var described map[string]any
	return described, json.Unmarshal(tool.Input, &described) == nil
}

// Filled gives a package write's mapped input with its schema defaults filled, so the values an approval binds are the
// values the write sends. Any other step's input is given back as it is.
func (t *Tools) Filled(s *plan.Step, input any) any {
	given, isObject := input.(map[string]any)
	described, ok := t.writeOf(s)
	if !isObject || !ok {
		return input
	}
	return defaulted(described, given)
}

// Labelled lays the plain label of each value of a package write's input whose schema names it, a oneOf of a const
// with a title, over a copy of an approval's shown values, under the reserved baori. prefix and the field's dotted
// path: an add-comment shows "internal note" or "public reply to the customer". Shown values with no label are given
// back as they are.
func (t *Tools) Labelled(s *plan.Step, shows, input map[string]any) map[string]any {
	described, ok := t.writeOf(s)
	if !ok {
		return shows
	}
	labels := map[string]any{}
	labelsOf(described, input, "baori.", labels)
	if len(labels) == 0 {
		return shows
	}
	labelled := maps.Clone(shows)
	if labelled == nil {
		labelled = map[string]any{}
	}
	maps.Copy(labelled, labels)
	return labelled
}

func labelsOf(schema, input map[string]any, prefix string, into map[string]any) {
	properties, _ := schema["properties"].(map[string]any)
	for _, name := range slices.Sorted(maps.Keys(properties)) {
		property, _ := properties[name].(map[string]any)
		value, present := input[name]
		if !present {
			continue
		}
		if inner, ok := value.(map[string]any); ok {
			labelsOf(property, inner, prefix+name+".", into)
			continue
		}
		if title := titleOf(property, value); title != "" {
			into[prefix+name] = title
		}
	}
}

func titleOf(property map[string]any, value any) string {
	choices, _ := property["oneOf"].([]any)
	for _, raw := range choices {
		choice, _ := raw.(map[string]any)
		if title, ok := choice["title"].(string); ok && choice["const"] == value {
			return title
		}
	}
	return ""
}
