package check

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"

	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// Answer is what the guard itself makes of a check in the plan. It evaluates data and never code.
type Answer int

const (
	False Answer = iota
	True
	CannotTell
)

// The ops of a check.
const (
	opOver     = ">"
	opAtLeast  = ">="
	opUnder    = "<"
	opAtMost   = "<="
	opSame     = "==="
	opNotSame  = "!=="
	LineMarker = "the line of "
)

// Evaluate judges a check on a context. A read absent at any segment, an ordered op on anything but two numbers
// and an op outside the six cannot be told. === and !== follow JavaScript's strict comparison on JSON values.
func Evaluate(check *plan.Check, values map[string]any) Answer {
	read, found := scope.LookupIn(values, check.Read)
	if !found {
		return CannotTell
	}
	switch check.Op {
	case opSame:
		return answerOf(StrictlyEqual(read, check.Value))
	case opNotSame:
		return answerOf(!StrictlyEqual(read, check.Value))
	case opOver, opAtLeast, opUnder, opAtMost:
		return ordered(check, read)
	default:
		return CannotTell
	}
}

func ordered(check *plan.Check, read any) Answer {
	left, leftNumber := NumberOf(read)
	right, rightNumber := NumberOf(check.Value)
	if !leftNumber || !rightNumber {
		return CannotTell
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

func answerOf(holds bool) Answer {
	if holds {
		return True
	}
	return False
}

// NumberOf reads a number by value, whatever Go type holds it.
func NumberOf(value any) (float64, bool) {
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

func StrictlyEqual(left, right any) bool {
	leftNumber, leftIsNumber := NumberOf(left)
	rightNumber, rightIsNumber := NumberOf(right)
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

func Words(check *plan.Check) string {
	return check.Read + " " + check.Op + " " + ValueWords(check.Value)
}

func ValueWords(value any) string {
	if number, isNumber := NumberOf(value); isNumber {
		return strconv.FormatFloat(number, 'f', -1, 64)
	}
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprint(value)
	}
	return string(data)
}
