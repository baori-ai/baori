package schema

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
)

// discriminator is a oneOf whose branches each require one field and hold it to a const of their own. The value then
// picks its branch by that field, so a refusal can name the real problem and not "matches 0 of the allowed shapes". And
// since only the picked branch can match, it alone is checked: the cost does not double with each level of nesting.
type discriminator struct {
	field    string
	values   []any
	branches []*node
}

// discriminatorOf finds the field every branch shares, or nil when the branches have none: the oneOf then works by
// counting. The branch nodes come in the order of the oneOf list.
func (c *compiler) discriminatorOf(s source, nodes []*node) *discriminator {
	list, _ := s.raw["oneOf"].([]any)
	consts := make([]map[string]any, 0, len(list))
	for _, item := range list {
		found, ok := c.constsOf(s.doc, item)
		if !ok {
			return nil
		}
		consts = append(consts, found)
	}
	if len(consts) == 0 {
		return nil
	}
	for _, field := range slices.Sorted(maps.Keys(consts[0])) {
		if values, ok := distinctValues(consts, field); ok {
			return &discriminator{field: field, values: values, branches: nodes}
		}
	}
	return nil
}

// constsOf lists the required fields a branch holds to a const.
func (c *compiler) constsOf(doc string, item any) (map[string]any, bool) {
	raw, ok := item.(map[string]any)
	if !ok {
		return nil, false
	}
	if ref, isText := raw["$ref"].(string); isText {
		_, behind, err := c.rawAt(doc, ref)
		if err != nil {
			return nil, false
		}
		raw = behind
	}
	properties, _ := raw["properties"].(map[string]any)
	required, _ := raw["required"].([]any)
	found := map[string]any{}
	for _, name := range required {
		text, _ := name.(string)
		property, _ := properties[text].(map[string]any)
		if value, hasConst := property["const"]; hasConst {
			found[text] = value
		}
	}
	return found, true
}

func distinctValues(consts []map[string]any, field string) ([]any, bool) {
	values := make([]any, 0, len(consts))
	for _, branch := range consts {
		value, ok := branch[field]
		if !ok || slices.ContainsFunc(values, func(seen any) bool { return reflect.DeepEqual(seen, value) }) {
			return nil, false
		}
		values = append(values, value)
	}
	return values, true
}

func (d *discriminator) check(value any, at string) []Problem {
	object, ok := value.(map[string]any)
	if !ok {
		return []Problem{{
			Pointer: at, Message: fmt.Sprintf("must be an object with the field %q", d.field), Value: quoted(value),
		}}
	}
	picked, present := object[d.field]
	if !present {
		return []Problem{{Pointer: at, Message: fmt.Sprintf("is missing the required field %q", d.field)}}
	}
	for i, candidate := range d.values {
		if reflect.DeepEqual(candidate, picked) {
			return d.branches[i].validate(value, at)
		}
	}
	return []Problem{{
		Pointer: childPath(at, d.field), Message: "must be one of " + quotedList(d.values), Value: quoted(picked),
	}}
}
