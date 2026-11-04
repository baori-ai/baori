package worker

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// errorKey is where a worker states a failure, on every endpoint.
const errorKey = "error"

// statedFailure reads the failure an answer states, or says why the answer is no usable one. The failure comes from the
// last error key alone, as JSON.parse reads it: decoding the whole answer into a struct would merge the fields of a
// same-key duplicate. Only a whole failure counts: on a write a stated failure settles that nothing happened and opens
// the fallback, so a message left out, a field beside it or the wrong shape leaves the write unknown (FR-47, FR-50). A
// null states no failure.
func statedFailure(head map[string]json.RawMessage, into any) (stated *wire.CallError, unusable string) {
	if key := caseVariant(head, into); key != "" {
		return nil, key + ", which differs only by case from a field"
	}
	raw, found := head[errorKey]
	if !found {
		return nil, ""
	}
	if err := json.Unmarshal(raw, &stated); err != nil {
		return nil, "an error of the wrong shape"
	}
	if stated == nil {
		return nil, ""
	}
	if stated.Message == "" {
		return nil, "an error with no message"
	}
	if key := fieldBeside(head, into); key != "" {
		return nil, "an error beside " + key
	}
	return stated, ""
}

// fieldBeside names the first key of an answer that is a field the guard reads, or nothing.
func fieldBeside(head map[string]json.RawMessage, into any) string {
	fields := fieldsOf(reflect.TypeOf(into))
	for _, key := range slices.Sorted(maps.Keys(head)) {
		if _, read := fields[key]; read {
			return key
		}
	}
	return ""
}

// caseVariant names the first key of an answer that differs only by case from a field the guard reads, or nothing.
// encoding/json folds case on a struct field and the worker's JSON.parse does not, so such a key could change what an
// answer means. It goes down through the fields the guard reads as structs, never into a value it only passes on.
func caseVariant(head map[string]json.RawMessage, into any) string {
	fields := fieldsOf(reflect.TypeOf(into))
	fields[errorKey] = reflect.TypeFor[wire.CallError]()
	return variantIn(head, fields)
}

func variantIn(object map[string]json.RawMessage, fields map[string]reflect.Type) string {
	for _, key := range slices.Sorted(maps.Keys(object)) {
		field, exact := fields[key]
		if !exact && foldsOntoOne(key, fields) {
			return key
		}
		if inner := variantBelow(object[key], field); inner != "" {
			return key + "." + inner
		}
	}
	return ""
}

func foldsOntoOne(key string, fields map[string]reflect.Type) bool {
	for name := range fields {
		if strings.EqualFold(key, name) {
			return true
		}
	}
	return false
}

func variantBelow(value json.RawMessage, field reflect.Type) string {
	fields := fieldsOf(field)
	if len(fields) == 0 {
		return ""
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(value, &object); err != nil {
		return ""
	}
	return variantIn(object, fields)
}

// fieldsOf lists a struct's JSON names; anything but a struct, or a pointer to one, has none.
func fieldsOf(shape reflect.Type) map[string]reflect.Type {
	fields := map[string]reflect.Type{}
	if shape == nil {
		return fields
	}
	for shape.Kind() == reflect.Pointer {
		shape = shape.Elem()
	}
	if shape.Kind() != reflect.Struct {
		return fields
	}
	for _, field := range reflect.VisibleFields(shape) {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if field.IsExported() && name != "" {
			fields[name] = field.Type
		}
	}
	return fields
}
