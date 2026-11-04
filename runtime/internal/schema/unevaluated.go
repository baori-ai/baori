package schema

import (
	"fmt"
	"maps"
	"slices"
)

// conditional lists the keywords whose evaluated fields depend on the value. With one of them beside it,
// unevaluatedProperties cannot be worked out at compile time, so it stays a compile error and the checker fails closed.
func conditional() []string {
	return []string{
		"oneOf", "anyOf", "if", "then", "else", "not", "additionalProperties", "patternProperties",
		"dependentSchemas", "$dynamicRef",
	}
}

// buildUnevaluated takes the one form plan.json uses: false, with the fields known at compile time from sibling
// properties, allOf and $ref.
func buildUnevaluated(c *compiler, s source, value any) (check, error) {
	if allowed, ok := value.(bool); !ok || allowed {
		return nil, fmt.Errorf("only false is supported, found %v", value)
	}
	names := map[string]bool{}
	if err := c.declared(s.doc, s.raw, names, map[string]bool{}); err != nil {
		return nil, err
	}
	return objectCheck(func(object map[string]any, at string) []Problem {
		var problems []Problem
		for _, name := range slices.Sorted(maps.Keys(object)) {
			if !names[name] {
				problems = append(problems, Problem{
					Pointer: childPath(at, name), Message: "is not allowed", Value: quoted(object[name]),
				})
			}
		}
		return problems
	}), nil
}

func (c *compiler) declared(doc string, raw map[string]any, into, seen map[string]bool) error {
	for _, keyword := range conditional() {
		if _, present := raw[keyword]; present {
			return fmt.Errorf("it cannot be worked out beside %s", keyword)
		}
	}
	if properties, present := raw["properties"]; present {
		object, ok := properties.(map[string]any)
		if !ok {
			return fmt.Errorf("properties must be an object")
		}
		for name := range object {
			into[name] = true
		}
	}
	if err := c.declaredInAll(doc, raw, into, seen); err != nil {
		return err
	}
	if ref, present := raw["$ref"]; present {
		return c.declaredBehind(doc, ref, into, seen)
	}
	return nil
}

func (c *compiler) declaredInAll(doc string, raw map[string]any, into, seen map[string]bool) error {
	all, present := raw["allOf"]
	if !present {
		return nil
	}
	list, ok := all.([]any)
	if !ok {
		return fmt.Errorf("allOf must be a list of schemas")
	}
	for _, item := range list {
		object, ok := item.(map[string]any)
		if !ok {
			return fmt.Errorf("allOf must be a list of schemas")
		}
		if err := c.declared(doc, object, into, seen); err != nil {
			return err
		}
	}
	return nil
}

func (c *compiler) declaredBehind(doc string, ref any, into, seen map[string]bool) error {
	text, ok := ref.(string)
	if !ok {
		return fmt.Errorf("$ref must be a string")
	}
	target, raw, err := c.rawAt(doc, text)
	if err != nil {
		return err
	}
	key := target + "#" + text
	if seen[key] {
		return nil
	}
	seen[key] = true
	return c.declared(target, raw, into, seen)
}

// rawAt reads the schema object behind a $ref without building it.
func (c *compiler) rawAt(doc, ref string) (string, map[string]any, error) {
	target, fragment, err := targetOf(doc, ref)
	if err != nil {
		return "", nil, err
	}
	root, ok := c.docs[target]
	if !ok {
		return "", nil, fmt.Errorf("the schema %q is not loaded, pass it to Compile", target)
	}
	value, err := lookup(root, fragment)
	if err != nil {
		return "", nil, fmt.Errorf("in schema %q: %w", target, err)
	}
	raw, ok := value.(map[string]any)
	if !ok {
		return "", nil, fmt.Errorf("the $ref %q does not reach an object", ref)
	}
	return target, raw, nil
}
