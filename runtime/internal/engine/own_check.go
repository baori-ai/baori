package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// ownAnswer is what the guard itself makes of a check in the plan. It evaluates data and never code.
type ownAnswer int

const (
	ownFalse ownAnswer = iota
	ownTrue
	cannotTell
)

// The ops of a check.
const (
	opOver     = ">"
	opAtLeast  = ">="
	opUnder    = "<"
	opAtMost   = "<="
	opSame     = "==="
	opNotSame  = "!=="
	lineMarker = "the line of "
)

// evaluateCheck judges a check on a context. A read absent at any segment, an ordered op on anything but two numbers
// and an op outside the six cannot be told. === and !== follow JavaScript's strict comparison on JSON values.
func evaluateCheck(check *plan.Check, values map[string]any) ownAnswer {
	read, found := scope.LookupIn(values, check.Read)
	if !found {
		return cannotTell
	}
	switch check.Op {
	case opSame:
		return answerOf(strictlyEqual(read, check.Value))
	case opNotSame:
		return answerOf(!strictlyEqual(read, check.Value))
	case opOver, opAtLeast, opUnder, opAtMost:
		return ordered(check, read)
	default:
		return cannotTell
	}
}

func ordered(check *plan.Check, read any) ownAnswer {
	left, leftNumber := numberOf(read)
	right, rightNumber := numberOf(check.Value)
	if !leftNumber || !rightNumber {
		return cannotTell
	}
	switch check.Op {
	case opOver:
		return answerOf(left > right)
	case opAtLeast:
		return answerOf(left >= right)
	case opUnder:
		return answerOf(left < right)
	default:
		return answerOf(left <= right)
	}
}

func answerOf(holds bool) ownAnswer {
	if holds {
		return ownTrue
	}
	return ownFalse
}

// numberOf reads a number by value, whatever Go type holds it.
func numberOf(value any) (float64, bool) {
	if number, isNumber := value.(json.Number); isNumber {
		parsed, err := number.Float64()
		return parsed, err == nil
	}
	shape := reflect.ValueOf(value)
	switch {
	case shape.CanInt():
		return float64(shape.Int()), true
	case shape.CanUint():
		return float64(shape.Uint()), true
	case shape.CanFloat():
		return shape.Float(), true
	default:
		return 0, false
	}
}

func strictlyEqual(left, right any) bool {
	leftNumber, leftIsNumber := numberOf(left)
	rightNumber, rightIsNumber := numberOf(right)
	if leftIsNumber || rightIsNumber {
		return leftIsNumber && rightIsNumber && leftNumber == rightNumber
	}
	switch typed := left.(type) {
	case nil, string, bool:
		return typed == right
	default:
		return false
	}
}

func checkWords(check *plan.Check) string {
	return check.Read + " " + check.Op + " " + valueWords(check.Value)
}

func valueWords(value any) string {
	if number, isNumber := numberOf(value); isNumber {
		return strconv.FormatFloat(number, 'f', -1, 64)
	}
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprint(value)
	}
	return string(data)
}

// falseReason says why a false from the worker cannot stand by the check alone, or nothing when the guard agrees.
func (r *runner) falseReason(a at, values map[string]any) string {
	check := a.step.Condition.Check
	if check == nil {
		return "the guard could not confirm the worker's false, as this condition has no check it can read"
	}
	own := evaluateCheck(check, values)
	if own == ownTrue {
		read, _ := scope.LookupIn(values, check.Read)
		return fmt.Sprintf("the worker answered false, but %s is %s, so the guard reads %s as true",
			check.Read, valueWords(read), checkWords(check))
	}
	if own == cannotTell {
		return "the guard could not tell from " + check.Read + " whether the worker's false is right"
	}
	if a.frame.scope.ReadsUntrusted([]string{check.Read}) {
		return check.Read + " holds outside content, so the guard does not rely on the worker's false"
	}
	return ""
}

// holdToTheLine maps what a skip would clear and holds every number in it to the line of an upper check, then every
// value in it to what the false was given (valueSeenReason). Either one asks people, since a false on the condition
// says nothing about a write beyond what the condition judged. A false on an approval with no binds clears nothing a
// send could later be held to, so it asks too.
func (r *runner) holdToTheLine(ctx context.Context, a at, read approvalRead) (approvalRead, *store.StepResult) {
	if a.step.Binds == "" {
		read.ask = true
		read.reason = noBindsSentence
		return read, nil
	}
	binding, failure := r.skipBinding(ctx, a, read.context)
	if failure != nil {
		return read, failure
	}
	held := read
	held.binding = binding
	check := a.step.Condition.Check
	if field, value, crossed := crossesLine(check, binding.Input); crossed {
		held.ask = true
		held.reason = fmt.Sprintf("the write's %s is %s, which crosses %s%s",
			field, valueWords(value), lineMarker, checkWords(check))
		return held, nil
	}
	if reason := valueSeenReason(binding.Input, read.context); reason != "" {
		held.ask = true
		held.reason = reason
	}
	return held, nil
}

// crossesLine finds the first number at or past the line, at any depth. Exactly at the line, > does not cross and >=
// does. Numbers held as text are not held: an order id such as 1042 would otherwise ask at the 1000 line.
func crossesLine(check *plan.Check, input any) (field string, value float64, crossed bool) {
	line, isNumber := numberOf(check.Value)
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
		if number, isNumber := numberOf(value); isNumber && crosses(number) {
			return path, number, true
		}
	}
	return "", 0, false
}

func joinField(path, key string) string {
	return strings.TrimPrefix(path+"."+key, ".")
}

// heldToTheLineOfASkip holds a fallback's whole input to the line of each upper check that cleared a skip of the write
// it falls back from. Nobody answered that skip, so a field of the fallback's own has only the line to answer to. A
// fallback under an approval a person answered is left to what the person approved.
func (w *writer) heldToTheLineOfASkip(origin string) error {
	for _, path := range w.r.approvalsBinding(origin) {
		approval, _ := w.r.result(path)
		check := skippedCheck(w.r.stepAt(path))
		if approval.Binding == nil || !approval.Binding.Skipped || check == nil {
			continue
		}
		if field, value, crossed := crossesLine(check, w.a.input); crossed {
			return fmt.Errorf("the approval at %s was skipped, and the fallback's %s is %s, which crosses %s%s",
				path, fieldWords(field), valueWords(value), lineMarker, checkWords(check))
		}
	}
	return nil
}

func skippedCheck(step *plan.Step) *plan.Check {
	if step.Condition == nil {
		return nil
	}
	return step.Condition.Check
}
