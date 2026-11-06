package engine

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const noBindsSentence = "this approval binds no write, so a skip would hold nothing"

// valueSeenReason says why a skip that passed the line rule cannot stand: a negative number anywhere in the bound
// input, or a leaf the context the false was given does not hold. That context does not hold the approval's own shown
// values. A value the context does not hold always asks, a computed one included, as the condition judged nothing about
// it.
func valueSeenReason(input, seen map[string]any) string {
	if field, value, found := firstLeaf(input, "", isBelowZero); found {
		return fmt.Sprintf("the write's %s is %s, which is below zero", field, valueWords(value))
	}
	known := contextLeaves(seen, nil)
	unseen := func(leaf any) bool {
		return !slices.ContainsFunc(known, func(held any) bool { return strictlyEqual(leaf, held) })
	}
	if field, value, found := firstLeaf(input, "", unseen); found {
		return fmt.Sprintf("the write's %s is %s, which the false never saw", field, valueWords(value))
	}
	return ""
}

func isBelowZero(leaf any) bool {
	number, isNumber := numberOf(leaf)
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

// heldToTheLinesAround refuses a write no approval binds, at its own path or up its path, in two cases. Beside an
// approval in a parallel group with no finished answer from a person, it is refused whatever the approval's check
// (D-01M6PVBY98YKS4CK21FN66GZEW). After an upper check earlier in plan order that was skipped or failed, it is refused
// when a number in it crosses the line. It reads the plan, since a sibling's saved result may not exist yet when this
// write starts.
func (w *writer) heldToTheLinesAround() error {
	for origin := w.a.path; origin != ""; origin = parentPath(origin) {
		if len(w.r.approvalsBinding(origin)) > 0 {
			return nil
		}
	}
	earlier := true
	var refusal error
	plan.Walk(w.r.top, func(path string, s *plan.Step) {
		if path == w.a.path {
			earlier = false
		}
		if refusal == nil && s.Kind == plan.KindApproval {
			refusal = w.heldToTheLineAt(path, s, earlier)
		}
	})
	return refusal
}

func (w *writer) heldToTheLineAt(path string, s *plan.Step, earlier bool) error {
	beside := w.r.besideInParallel(path, w.a.path)
	words := w.r.nobodyAnswered(path, earlier, beside)
	if words == "" {
		return nil
	}
	if check := skippedCheck(s); check != nil {
		if field, value, crossed := crossesLine(check, w.a.input); crossed {
			return fmt.Errorf("the approval at %s %s, and this write's %s is %s, which crosses %s%s",
				path, words, fieldWords(field), valueWords(value), lineMarker, checkWords(check))
		}
	}
	if beside {
		return fmt.Errorf("the approval at %s %s, and this write runs beside it with no approval of its own",
			path, words)
	}
	return nil
}

// fieldWords names a field of an input, or the input itself when that is one value.
func fieldWords(field string) string {
	if field == "" {
		return "whole input"
	}
	return field
}

// nobodyAnswered says how an approval leaves a write with no person's answer behind it, or nothing when it does not.
func (r *runner) nobodyAnswered(path string, earlier, beside bool) string {
	approval, _ := r.result(path)
	if approval.Binding != nil && approval.Binding.Skipped && (earlier || beside) {
		return "was skipped"
	}
	if approval.Status == events.StatusFailed && earlier {
		return "failed, so no person's answer stands"
	}
	if approval.Status != events.StatusDone && beside {
		return "has no answer from a person yet"
	}
	return ""
}

// besideInParallel tells whether the nearest group holding both steps is a parallel one, so neither waits for the
// other. A step's own fallback is not beside it: it runs only after the step has ended.
func (r *runner) besideInParallel(one, other string) bool {
	if strings.HasPrefix(other, one+".") {
		return false
	}
	for group := parentPath(one); group != ""; group = parentPath(group) {
		if strings.HasPrefix(other, group+".") {
			return r.stepAt(group).Kind == plan.KindParallel
		}
	}
	return false
}

// readHeldToASkip holds a read step under a write's path to the line of a skip of that write, as a write fallback is
// held. A fallback under an approval a person answered is left to what the person approved.
func (r *runner) readHeldToASkip(a at) (store.StepResult, bool) {
	w := &writer{r: r, a: a}
	for origin := parentPath(a.path); origin != ""; origin = parentPath(origin) {
		if err := w.heldToTheLineOfASkip(origin); err != nil {
			return w.refuse(events.NameApprovalRefused, err.Error(), 1), true
		}
	}
	return store.StepResult{}, false
}
