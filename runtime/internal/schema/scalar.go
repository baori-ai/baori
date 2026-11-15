package schema

import (
	"fmt"
	"math"
	"reflect"
	"regexp"
	"strings"
	"unicode/utf8"
)

func buildType(_ *compiler, _ source, value any) (check, error) {
	names, err := typeNames(value)
	if err != nil {
		return nil, err
	}
	tests := make([]func(any) bool, 0, len(names))
	for _, name := range names {
		test, known := typeTests()[name]
		if !known {
			return nil, fmt.Errorf("%q is not a JSON type", name)
		}
		tests = append(tests, test)
	}
	return func(got any, at string) []Problem {
		for _, test := range tests {
			if test(got) {
				return nil
			}
		}
		return []Problem{{Pointer: at, Message: "is not of type " + strings.Join(names, " or "), Value: quoted(got)}}
	}, nil
}

// typeNames reads type as one name or a list of names, as a schema of a value that may be null writes it.
func typeNames(value any) ([]string, error) {
	if name, ok := value.(string); ok {
		return []string{name}, nil
	}
	list, ok := value.([]any)
	if !ok || len(list) == 0 {
		return nil, fmt.Errorf("must be a string or a list of strings")
	}
	names := make([]string, 0, len(list))
	for _, item := range list {
		name, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("must be a string or a list of strings")
		}
		names = append(names, name)
	}
	return names, nil
}

func typeTests() map[string]func(any) bool {
	return map[string]func(any) bool{
		"string":  func(v any) bool { _, ok := v.(string); return ok },
		"number":  func(v any) bool { _, ok := v.(float64); return ok },
		"integer": func(v any) bool { n, ok := v.(float64); return ok && n == math.Trunc(n) },
		"boolean": func(v any) bool { _, ok := v.(bool); return ok },
		"object":  func(v any) bool { _, ok := v.(map[string]any); return ok },
		"array":   func(v any) bool { _, ok := v.([]any); return ok },
		"null":    func(v any) bool { return v == nil },
	}
}

func buildConst(_ *compiler, _ source, value any) (check, error) {
	return func(got any, at string) []Problem {
		if !reflect.DeepEqual(got, value) {
			return []Problem{{Pointer: at, Message: "must be " + quoted(value), Value: quoted(got)}}
		}
		return nil
	}, nil
}

func buildEnum(_ *compiler, _ source, value any) (check, error) {
	list, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("must be a list")
	}
	return func(got any, at string) []Problem {
		for _, want := range list {
			if reflect.DeepEqual(got, want) {
				return nil
			}
		}
		return []Problem{{Pointer: at, Message: "must be one of " + quotedList(list), Value: quoted(got)}}
	}, nil
}

func buildMinLength(_ *compiler, _ source, value any) (check, error) {
	limit, err := whole(value)
	if err != nil {
		return nil, err
	}
	return stringCheck(func(text, at string) []Problem {
		if utf8.RuneCountInString(text) < limit {
			return []Problem{{Pointer: at, Message: fmt.Sprintf("is shorter than %d characters", limit), Value: quoted(text)}}
		}
		return nil
	}), nil
}

func buildMaxLength(_ *compiler, _ source, value any) (check, error) {
	limit, err := whole(value)
	if err != nil {
		return nil, err
	}
	return stringCheck(func(text, at string) []Problem {
		if utf8.RuneCountInString(text) > limit {
			return []Problem{{Pointer: at, Message: fmt.Sprintf("is longer than %d characters", limit), Value: quoted(text)}}
		}
		return nil
	}), nil
}

func buildPattern(_ *compiler, _ source, value any) (check, error) {
	text, ok := value.(string)
	if !ok {
		return nil, fmt.Errorf("must be a string")
	}
	pattern, err := regexp.Compile(text)
	if err != nil {
		return nil, fmt.Errorf("must be a regular expression: %w", err)
	}
	return stringCheck(func(got, at string) []Problem {
		if !pattern.MatchString(got) {
			return []Problem{{Pointer: at, Message: "does not match the pattern " + text, Value: quoted(got)}}
		}
		return nil
	}), nil
}

func stringCheck(inner func(text, at string) []Problem) check {
	return func(value any, at string) []Problem {
		text, ok := value.(string)
		if !ok {
			return nil
		}
		return inner(text, at)
	}
}

func buildMinimum(_ *compiler, _ source, value any) (check, error) {
	limit, ok := value.(float64)
	if !ok {
		return nil, fmt.Errorf("must be a number")
	}
	return func(got any, at string) []Problem {
		number, ok := got.(float64)
		if ok && number < limit {
			return []Problem{{Pointer: at, Message: fmt.Sprintf("must be at least %v", limit), Value: quoted(number)}}
		}
		return nil
	}, nil
}

func buildMaximum(_ *compiler, _ source, value any) (check, error) {
	limit, ok := value.(float64)
	if !ok {
		return nil, fmt.Errorf("must be a number")
	}
	return func(got any, at string) []Problem {
		number, ok := got.(float64)
		if ok && number > limit {
			return []Problem{{Pointer: at, Message: fmt.Sprintf("must be at most %v", limit), Value: quoted(number)}}
		}
		return nil
	}, nil
}

func buildItems(c *compiler, s source, _ any) (check, error) {
	n, err := c.at(s.doc, s.under("items"))
	if err != nil {
		return nil, err
	}
	return listCheck(func(list []any, at string) []Problem {
		var problems []Problem
		for i, item := range list {
			problems = append(problems, n.validate(item, fmt.Sprintf("%s/%d", at, i))...)
		}
		return problems
	}), nil
}

func buildUniqueItems(_ *compiler, _ source, value any) (check, error) {
	required, ok := value.(bool)
	if !ok {
		return nil, fmt.Errorf("must be a boolean")
	}
	return listCheck(func(list []any, at string) []Problem {
		for i := range list {
			for j := range i {
				if required && reflect.DeepEqual(list[i], list[j]) {
					return []Problem{{Pointer: at, Message: "repeats an item", Value: quoted(list[i])}}
				}
			}
		}
		return nil
	}), nil
}

func buildMinItems(_ *compiler, _ source, value any) (check, error) {
	limit, err := whole(value)
	if err != nil {
		return nil, err
	}
	return listCheck(func(list []any, at string) []Problem {
		if len(list) < limit {
			return []Problem{{
				Pointer: at, Message: fmt.Sprintf("has %d items, fewer than the %d it needs", len(list), limit),
			}}
		}
		return nil
	}), nil
}

func buildMaxItems(_ *compiler, _ source, value any) (check, error) {
	limit, err := whole(value)
	if err != nil {
		return nil, err
	}
	return listCheck(func(list []any, at string) []Problem {
		if len(list) > limit {
			return []Problem{{
				Pointer: at, Message: fmt.Sprintf("has %d items, more than the %d it may hold", len(list), limit),
			}}
		}
		return nil
	}), nil
}

func listCheck(inner func(list []any, at string) []Problem) check {
	return func(value any, at string) []Problem {
		list, ok := value.([]any)
		if !ok {
			return nil
		}
		return inner(list, at)
	}
}

// buildUntrusted reads the trust mark of a run input field (ruling A). It is an annotation the guard reads to mark the
// field's value untrusted, so it checks nothing about the value; it must be a boolean.
func buildUntrusted(_ *compiler, _ source, value any) (check, error) {
	if _, ok := value.(bool); !ok {
		return nil, fmt.Errorf("must be a boolean")
	}
	return func(any, string) []Problem { return nil }, nil
}
