package bind

import (
	"maps"
	"slices"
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

// Overlap gives the first pair of names, in sorted order, where one is a whole-segment parent of the other, such as
// "message" and "message.subject". A change holding both would set the same value twice, so callers refuse it as not
// changeable before it is applied. It tells whether there is such a pair.
func Overlap(names []string) (string, string, bool) {
	sorted := slices.Sorted(slices.Values(names))
	for i, parent := range sorted {
		for _, child := range sorted[i+1:] {
			if strings.HasPrefix(child, parent+pathSeparator) {
				return parent, child, true
			}
		}
	}
	return "", "", false
}

// Apply gives the input a person approved: what was proposed, with their changes laid over it. A name with no dot, or
// a literal top-level key of the proposal, is set at the top level. A dotted name that reaches an existing value sets
// only that leaf, in a copy of every object on its way, so the proposal is never changed and every sibling stays as it
// was. A dotted name the proposal has no value at never creates a branch: it stays a top-level key of its own name.
// Changes are laid in sorted name order, so the result never depends on map order; the guard refuses overlapping names
// before this, and a leaf whose path no longer holds an object is left out rather than written.
func Apply(proposed, change map[string]any) map[string]any {
	final := maps.Clone(proposed)
	if final == nil {
		final = map[string]any{}
	}
	for _, name := range slices.Sorted(maps.Keys(change)) {
		value := change[name]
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
// were. When a segment on the way is no longer an object, put gives the object back unchanged.
func put(object map[string]any, segments []string, value any) map[string]any {
	if len(segments) == 1 {
		copied := maps.Clone(object)
		copied[segments[0]] = value
		return copied
	}
	inner, isObject := object[segments[0]].(map[string]any)
	if !isObject {
		return object
	}
	copied := maps.Clone(object)
	copied[segments[0]] = put(inner, segments[1:], value)
	return copied
}
