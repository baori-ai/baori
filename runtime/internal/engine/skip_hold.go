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

// heldToTheLinesAround refuses a write no approval binds, at its own path or up its path, when a number in it crosses
// the line of an upper check that nobody answered: one earlier in plan order with a recorded skip, or one beside it in
// a parallel group with no finished answer from a person. It reads the plan, since a sibling's saved result may not
// exist yet when this write starts.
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
	check := skippedCheck(s)
	if check == nil {
		return nil
	}
	words := w.r.nobodyAnswered(path, w.a.path, earlier)
	if words == "" {
		return nil
	}
	field, value, crossed := crossesLine(check, w.a.input)
	if !crossed {
		return nil
	}
	if field == "" {
		field = "whole input"
	}
	return fmt.Errorf("the approval at %s %s, and this write's %s is %s, which crosses %s%s",
		path, words, field, valueWords(value), lineMarker, checkWords(check))
}

// nobodyAnswered says how an approval leaves a write with no person's answer behind it, or nothing when it does not.
func (r *runner) nobodyAnswered(path, write string, earlier bool) string {
	approval, _ := r.result(path)
	if approval.Binding != nil && approval.Binding.Skipped && (earlier || r.besideInParallel(path, write)) {
		return "was skipped"
	}
	if approval.Status != events.StatusDone && r.besideInParallel(path, write) {
		return "has no answer from a person yet"
	}
	return ""
}

// besideInParallel tells whether the nearest group holding both steps is a parallel one, so neither waits for the
// other.
func (r *runner) besideInParallel(one, other string) bool {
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
