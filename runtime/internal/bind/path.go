package bind

import (
	"maps"
	"strings"
)

// pathSeparator splits a dotted change name into the keys it walks, one whole segment each.
const pathSeparator = "."

// At reads the value a change name points at. A literal top-level key of that exact name wins; otherwise a dotted name
// walks one object per whole segment, so "message.subject" reads the subject inside message and never a key that only
// starts with it. It tells whether the value is there.
func At(object map[string]any, name string) (any, bool) {
	if value, found := object[name]; found {
		return value, true
	}
	segments := strings.Split(name, pathSeparator)
	if len(segments) < 2 {
		return nil, false
	}
	var current any = object
	for _, segment := range segments {
		inner, isObject := current.(map[string]any)
		if !isObject {
			return nil, false
		}
		value, found := inner[segment]
		if !found {
			return nil, false
		}
		current = value
	}
	return current, true
}

// Apply gives the input a person approved: what was proposed, with their changes laid over it. A name with no dot, or
// a literal top-level key of the proposal, is set at the top level. A dotted name that reaches an existing value sets
// only that leaf, in a copy of every object on its way, so the proposal is never changed and every sibling stays as it
// was. A dotted name the proposal has no value at never creates a branch: it stays a top-level key of its own name.
func Apply(proposed, change map[string]any) map[string]any {
	final := maps.Clone(proposed)
	if final == nil {
		final = map[string]any{}
	}
	for name, value := range change {
		if _, literal := proposed[name]; literal || !strings.Contains(name, pathSeparator) {
			final[name] = value
			continue
		}
		if _, reaches := At(proposed, name); !reaches {
			final[name] = value
			continue
		}
		final = put(final, strings.Split(name, pathSeparator), value)
	}
	return final
}

// put sets the leaf at the segments inside a copy of each object on the way, leaving the objects it was given as they
// were. The caller has checked every segment is there.
func put(object map[string]any, segments []string, value any) map[string]any {
	copied := maps.Clone(object)
	if len(segments) == 1 {
		copied[segments[0]] = value
		return copied
	}
	inner, _ := copied[segments[0]].(map[string]any)
	copied[segments[0]] = put(inner, segments[1:], value)
	return copied
}
