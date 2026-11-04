package schema

import (
	"fmt"
	"slices"
)

func buildRequired(_ *compiler, _ source, value any) (check, error) {
	names, err := stringList(value)
	if err != nil {
		return nil, err
	}
	return objectCheck(func(object map[string]any, at string) []Problem {
		var problems []Problem
		for _, name := range names {
			if _, ok := object[name]; !ok {
				problems = append(problems, Problem{
					Pointer: at, Message: fmt.Sprintf("is missing the required field %q", name),
				})
			}
		}
		return problems
	}), nil
}

func buildProperties(c *compiler, s source, value any) (check, error) {
	properties, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("must be an object")
	}
	base := s.under("properties")
	nodes := make(map[string]*node, len(properties))
	for name := range properties {
		n, err := c.at(s.doc, source{at: base}.under(name))
		if err != nil {
			return nil, err
		}
		nodes[name] = n
	}
	return objectCheck(func(object map[string]any, at string) []Problem {
		var problems []Problem
		for name, n := range nodes {
			if field, ok := object[name]; ok {
				problems = append(problems, n.validate(field, childPath(at, name))...)
			}
		}
		return problems
	}), nil
}

func buildAdditional(c *compiler, s source, _ any) (check, error) {
	n, err := c.at(s.doc, s.under("additionalProperties"))
	if err != nil {
		return nil, err
	}
	declared, _ := s.raw["properties"].(map[string]any)
	return objectCheck(func(object map[string]any, at string) []Problem {
		var problems []Problem
		for name, field := range object {
			if _, ok := declared[name]; !ok {
				problems = append(problems, n.validate(field, childPath(at, name))...)
			}
		}
		return problems
	}), nil
}

func buildPropertyNames(c *compiler, s source, _ any) (check, error) {
	n, err := c.at(s.doc, s.under("propertyNames"))
	if err != nil {
		return nil, err
	}
	return objectCheck(func(object map[string]any, at string) []Problem {
		var problems []Problem
		for name := range object {
			problems = append(problems, n.validate(name, childPath(at, name))...)
		}
		return problems
	}), nil
}

func buildMinProperties(_ *compiler, _ source, value any) (check, error) {
	limit, err := whole(value)
	if err != nil {
		return nil, err
	}
	return objectCheck(func(object map[string]any, at string) []Problem {
		if len(object) < limit {
			return []Problem{{
				Pointer: at, Message: fmt.Sprintf("has %d fields, fewer than the %d it needs", len(object), limit),
			}}
		}
		return nil
	}), nil
}

func objectCheck(inner func(object map[string]any, at string) []Problem) check {
	return func(value any, at string) []Problem {
		object, ok := value.(map[string]any)
		if !ok {
			return nil
		}
		return inner(object, at)
	}
}

func stringList(value any) ([]string, error) {
	list, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("must be a list of strings")
	}
	names := make([]string, 0, len(list))
	for _, item := range list {
		name, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("must be a list of strings")
		}
		names = append(names, name)
	}
	return slices.Clip(names), nil
}

func whole(value any) (int, error) {
	number, ok := value.(float64)
	if !ok || number != float64(int(number)) {
		return 0, fmt.Errorf("must be a whole number")
	}
	return int(number), nil
}
