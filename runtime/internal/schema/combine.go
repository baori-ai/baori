package schema

import "fmt"

func buildRef(c *compiler, s source, value any) (check, error) {
	ref, ok := value.(string)
	if !ok {
		return nil, fmt.Errorf("must be a string")
	}
	n, err := c.resolve(s.doc, ref)
	if err != nil {
		return nil, err
	}
	return n.validate, nil
}

func branches(c *compiler, s source, keyword string) ([]*node, error) {
	list, ok := s.raw[keyword].([]any)
	if !ok {
		return nil, fmt.Errorf("must be a list of schemas")
	}
	nodes := make([]*node, 0, len(list))
	for i := range list {
		n, err := c.at(s.doc, source{at: s.under(keyword)}.under(fmt.Sprint(i)))
		if err != nil {
			return nil, err
		}
		nodes = append(nodes, n)
	}
	return nodes, nil
}

func matching(nodes []*node, value any) int {
	count := 0
	for _, n := range nodes {
		if len(n.validate(value, "")) == 0 {
			count++
		}
	}
	return count
}

func buildOneOf(c *compiler, s source, _ any) (check, error) {
	nodes, err := branches(c, s, "oneOf")
	if err != nil {
		return nil, err
	}
	if tag := c.discriminatorOf(s, nodes); tag != nil {
		return tag.check, nil
	}
	return func(value any, at string) []Problem {
		count := matching(nodes, value)
		if count != 1 {
			return []Problem{{
				Pointer: at, Message: fmt.Sprintf("matches %d of the allowed shapes, it must match exactly one", count),
			}}
		}
		return nil
	}, nil
}

func buildAnyOf(c *compiler, s source, _ any) (check, error) {
	nodes, err := branches(c, s, "anyOf")
	if err != nil {
		return nil, err
	}
	return func(value any, at string) []Problem {
		if matching(nodes, value) == 0 {
			return []Problem{{Pointer: at, Message: "matches none of the allowed shapes"}}
		}
		return nil
	}, nil
}

func buildAllOf(c *compiler, s source, _ any) (check, error) {
	nodes, err := branches(c, s, "allOf")
	if err != nil {
		return nil, err
	}
	return func(value any, at string) []Problem {
		var problems []Problem
		for _, n := range nodes {
			problems = append(problems, n.validate(value, at)...)
		}
		return problems
	}, nil
}

func buildIf(c *compiler, s source, _ any) (check, error) {
	condition, err := c.at(s.doc, s.under("if"))
	if err != nil {
		return nil, err
	}
	then, err := optionalBranch(c, s, "then")
	if err != nil {
		return nil, err
	}
	otherwise, err := optionalBranch(c, s, "else")
	if err != nil {
		return nil, err
	}
	return func(value any, at string) []Problem {
		if len(condition.validate(value, "")) == 0 {
			return then.validate(value, at)
		}
		return otherwise.validate(value, at)
	}, nil
}

func optionalBranch(c *compiler, s source, keyword string) (*node, error) {
	if _, present := s.raw[keyword]; !present {
		return &node{}, nil
	}
	return c.at(s.doc, s.under(keyword))
}
