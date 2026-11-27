package projection

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// errNotJSON marks a file of the image layout that is not one JSON value.
var errNotJSON = errors.New("the image layout holds a file that is not one JSON value; rebuild the image")

// member is one key and value of a JSON object, in the order the file wrote them.
type member struct {
	key   string
	value any
}

// object is a JSON object that keeps its key order, as JavaScript's Object.values walks it, so the projection is
// derived from the steps in the order the TypeScript release derives it.
type object []member

// get is the value of a key, or nil when the object lacks it; a key written twice keeps its last value.
func (o object) get(key string) any {
	var found any
	for _, one := range o {
		if one.key == key {
			found = one.value
		}
	}
	return found
}

// readOrdered reads one JSON value: an object keeps its key order, a number stays a json.Number, and a string, a
// boolean or null is itself.
func readOrdered(raw []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	value, err := orderedValue(decoder)
	if err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errNotJSON
	}
	return value, nil
}

func orderedValue(decoder *json.Decoder) (any, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errNotJSON, err)
	}
	switch token {
	case json.Delim('{'):
		return orderedObject(decoder)
	case json.Delim('['):
		return orderedList(decoder)
	default:
		return token, nil
	}
}

func orderedObject(decoder *json.Decoder) (any, error) {
	out := object{}
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errNotJSON, err)
		}
		value, err := orderedValue(decoder)
		if err != nil {
			return nil, err
		}
		out = append(out, member{key: fmt.Sprint(key), value: value})
	}
	_, err := decoder.Token()
	return out, err
}

func orderedList(decoder *json.Decoder) (any, error) {
	out := []any{}
	for decoder.More() {
		value, err := orderedValue(decoder)
		if err != nil {
			return nil, err
		}
		out = append(out, value)
	}
	_, err := decoder.Token()
	return out, err
}
