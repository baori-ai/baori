package check

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/engine/planpath"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// CrossesLine finds the first number at or past the line, at any depth. Exactly at the line, > does not cross and >=
// does. Numbers held as text are not held: an order id such as 1042 would otherwise ask at the 1000 line.
func CrossesLine(check *plan.Check, input any) (field string, value float64, crossed bool) {
	line, isNumber := NumberOf(check.Value)
	if !isNumber || (check.Op != opOver && check.Op != opAtLeast) {
		return "", 0, false
	}
	return firstCrossing(input, "", func(number float64) bool {
		if check.Op == opOver {
			return number > line
		}
		return number >= line
	})
}

func firstCrossing(value any, path string, crosses func(float64) bool) (string, float64, bool) {
	switch typed := value.(type) {
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(typed)) {
			if field, number, found := firstCrossing(typed[key], joinField(path, key), crosses); found {
				return field, number, true
			}
		}
	case []any:
		for i, item := range typed {
			if field, number, found := firstCrossing(item, joinField(path, strconv.Itoa(i)), crosses); found {
				return field, number, true
			}
		}
	default:
		if number, isNumber := NumberOf(value); isNumber && crosses(number) {
			return path, number, true
		}
	}
	return "", 0, false
}

func joinField(path, key string) string {
	return strings.TrimPrefix(path+"."+key, ".")
}

// ValueSeenReason says why a skip that passed the line rule cannot stand: a negative number anywhere in the bound
// input, or a leaf the context the false was given does not hold. That context does not hold the approval's own shown
// values. A value the context does not hold always asks, a computed one included, as the condition judged nothing about
// it.
func ValueSeenReason(input, seen map[string]any) string {
	if field, value, found := firstLeaf(input, "", isBelowZero); found {
		return fmt.Sprintf("the write's %s is %s, which is below zero", field, ValueWords(value))
	}
	known := contextLeaves(seen, nil)
	unseen := func(leaf any) bool {
		return !slices.ContainsFunc(known, func(held any) bool { return StrictlyEqual(leaf, held) })
	}
	if field, value, found := firstLeaf(input, "", unseen); found {
		return fmt.Sprintf("the write's %s is %s, which the false never saw", field, ValueWords(value))
	}
	return ""
}

func isBelowZero(leaf any) bool {
	number, isNumber := NumberOf(leaf)
	return isNumber && number < 0
}

func contextLeaves(value any, found []any) []any {
	switch typed := value.(type) {
	case map[string]any:
		for _, item := range typed {
			found = contextLeaves(item, found)
		}
	case []any:
		for _, item := range typed {
			found = contextLeaves(item, found)
		}
	default:
		found = append(found, value)
	}
	return found
}

// firstLeaf finds the first leaf the test holds for, keys in sorted order. A leaf is any value that is not an object or
// an array.
func firstLeaf(value any, path string, test func(any) bool) (string, any, bool) {
	switch typed := value.(type) {
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(typed)) {
			if field, leaf, found := firstLeaf(typed[key], joinField(path, key), test); found {
				return field, leaf, true
			}
		}
	case []any:
		for i, item := range typed {
			if field, leaf, found := firstLeaf(item, joinField(path, strconv.Itoa(i)), test); found {
				return field, leaf, true
			}
		}
	default:
		return path, value, test(value)
	}
	return "", nil, false
}

// FieldWords names a field of an input, or the input itself when that is one value.
func FieldWords(field string) string {
	if field == "" {
		return "whole input"
	}
	return field
}

// SkippedCheck gives the check of a step, or nil when it has no condition.
func SkippedCheck(step *plan.Step) *plan.Check {
	if step.Condition == nil {
		return nil
	}
	return step.Condition.Check
}

// SkipCrossed says how an input crosses the line of the check that cleared the skip of the approval at a path, or
// nothing when it does not.
func SkipCrossed(path string, judged *plan.Check, input any) error {
	if field, value, crossed := CrossesLine(judged, input); crossed {
		return fmt.Errorf("the approval at %s was skipped, and the fallback's %s is %s, which crosses %s%s",
			path, FieldWords(field), ValueWords(value), LineMarker, Words(judged))
	}
	return nil
}

// SkipsCrossed holds an input to the line of the check of each approval, at the paths given, that a skip cleared.
func SkipsCrossed(top *plan.Plan, paths []string, result func(string) (store.StepResult, bool), input any) error {
	for _, path := range paths {
		approval, _ := result(path)
		judged := SkippedCheck(planpath.StepAt(top, path))
		if approval.Binding == nil || !approval.Binding.Skipped || judged == nil {
			continue
		}
		if err := SkipCrossed(path, judged, input); err != nil {
			return err
		}
	}
	return nil
}
