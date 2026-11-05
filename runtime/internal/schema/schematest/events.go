// Package schematest holds a check of an event stream for the tests. Production validates no event stream, so this is
// test code in a package the tests of several packages can import, the way worker/workertest is.
package schematest

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/schema"
)

// Events checks an event against events.json: Compile on the document without its root unevaluatedProperties, which
// Compile refuses beside oneOf, then the keys that keyword closes, by the type of the event.
type Events struct {
	open   *schema.Schema
	fields map[string]map[string]bool
}

// CompileEvents builds the check. It reads only the properties of each def oneOf reaches, so a field a def gained any
// other way is refused here, and a test fails, rather than let through.
func CompileEvents(eventsDoc []byte, others ...[]byte) (*Events, error) {
	var root map[string]any
	if err := json.Unmarshal(eventsDoc, &root); err != nil {
		return nil, fmt.Errorf("the events schema is not valid JSON: %w", err)
	}
	fields := fieldsByType(root)
	if len(fields) == 0 {
		return nil, errors.New("the events schema names no event type in its oneOf")
	}
	delete(root, "unevaluatedProperties")
	opened, err := json.Marshal(root)
	if err != nil {
		return nil, fmt.Errorf("encoding the events schema: %w", err)
	}
	open, err := schema.Compile("", append([][]byte{opened}, others...)...)
	if err != nil {
		return nil, fmt.Errorf("compiling the events schema: %w", err)
	}
	return &Events{open: open, fields: fields}, nil
}

// Validate gives every problem Compile's check finds, and each key the event's type does not declare.
func (e *Events) Validate(value any) []schema.Problem {
	problems := e.open.Validate(value)
	event, isObject := value.(map[string]any)
	if !isObject {
		return problems
	}
	name, _ := event["type"].(string)
	fields, known := e.fields[name]
	if !known {
		return append(problems, schema.Problem{Pointer: "/type", Message: "is not a type of event"})
	}
	for _, key := range slices.Sorted(maps.Keys(event)) {
		if !fields[key] {
			problems = append(problems, schema.Problem{Pointer: "/" + key, Message: "is not allowed on " + name})
		}
	}
	return problems
}

func fieldsByType(root map[string]any) map[string]map[string]bool {
	defs, _ := root["$defs"].(map[string]any)
	branches, _ := root["oneOf"].([]any)
	shared, _ := root["properties"].(map[string]any)
	fields := map[string]map[string]bool{}
	for _, branch := range branches {
		object, _ := branch.(map[string]any)
		ref, _ := object["$ref"].(string)
		def, _ := defs[strings.TrimPrefix(ref, "#/$defs/")].(map[string]any)
		declared, _ := def["properties"].(map[string]any)
		typeField, _ := declared["type"].(map[string]any)
		for _, name := range typeNames(typeField) {
			fields[name] = map[string]bool{}
			for _, names := range []map[string]any{shared, declared} {
				for key := range names {
					fields[name][key] = true
				}
			}
		}
	}
	return fields
}

func typeNames(field map[string]any) []string {
	names := []string{}
	if name, isConst := field["const"].(string); isConst {
		names = append(names, name)
	}
	list, _ := field["enum"].([]any)
	for _, item := range list {
		if name, isText := item.(string); isText {
			names = append(names, name)
		}
	}
	return names
}
