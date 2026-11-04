// Package schema is a small JSON Schema 2020-12 checker that fails closed: a keyword it does not know is a compile
// error, so it never passes what it could not check.
package schema

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Problem says where a value breaks a schema and how. Value holds the value as a sentence would name it, when the
// problem has one.
type Problem struct {
	Pointer string
	Message string
	Value   string
}

// String gives the problem as one sentence, without the value: at run time the value may be anything a worker gave.
func (p Problem) String() string {
	return p.subject() + " " + p.Message
}

// Named gives the sentence with the value in it, for a developer reading a refusal of their own file.
func (p Problem) Named() string {
	if p.Value == "" {
		return p.String()
	}
	return fmt.Sprintf("%s is %s, it %s", p.subject(), p.Value, p.Message)
}

func (p Problem) subject() string {
	if p.Pointer == "" {
		return "the value"
	}
	return p.Pointer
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

// Validate checks a value decoded from JSON and returns every problem it finds, in a stated order: by path, array
// indexes compared as numbers, then by message. So the first problem is the same one every time.
func (s *Schema) Validate(value any) []Problem {
	problems := s.root.validate(value, "")
	slices.SortStableFunc(problems, compareProblems)
	return problems
}

func compareProblems(a, b Problem) int {
	if byPath := comparePaths(a.Pointer, b.Pointer); byPath != 0 {
		return byPath
	}
	return strings.Compare(a.Named(), b.Named())
}

func comparePaths(a, b string) int {
	left, right := strings.Split(a, "/"), strings.Split(b, "/")
	for i := range min(len(left), len(right)) {
		if bySegment := compareSegments(left[i], right[i]); bySegment != 0 {
			return bySegment
		}
	}
	return len(left) - len(right)
}

func compareSegments(a, b string) int {
	left, leftErr := strconv.Atoi(a)
	right, rightErr := strconv.Atoi(b)
	if leftErr == nil && rightErr == nil && left != right {
		return left - right
	}
	return strings.Compare(a, b)
}
