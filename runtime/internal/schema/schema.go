// Package schema is a small JSON Schema 2020-12 checker that fails closed: a keyword it does not know is a compile
// error, so it never passes what it could not check.
package schema

import "fmt"

// Problem says where a value breaks a schema and how.
type Problem struct {
	Pointer string
	Message string
}

// String gives the problem as one sentence.
func (p Problem) String() string {
	if p.Pointer == "" {
		return "the value " + p.Message
	}
	return fmt.Sprintf("%s %s", p.Pointer, p.Message)
}

type check func(value any, at string) []Problem

type node struct {
	checks []check
}

func (n *node) validate(value any, at string) []Problem {
	var problems []Problem
	for _, c := range n.checks {
		problems = append(problems, c(value, at)...)
	}
	return problems
}

// Schema is a compiled schema, ready to validate decoded JSON.
type Schema struct {
	root *node
}

// Validate checks a value decoded from JSON and returns every problem it finds.
func (s *Schema) Validate(value any) []Problem {
	return s.root.validate(value, "")
}
