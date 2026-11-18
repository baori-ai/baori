package registration

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
)

// body is a registration's address and events in the recipe's encoding: a JSON object whose dotted field names nest,
// or a form whose list field repeats with [] after its name.
func (c Client) body(want Want) []byte {
	if c.Recipe.Encoding == EncodingForm {
		form := url.Values{}
		form.Set(c.Recipe.Address, want.Address)
		for _, event := range want.Events {
			form.Add(c.Recipe.Events+"[]", event)
		}
		return []byte(form.Encode())
	}
	object := map[string]any{}
	put(object, c.Recipe.Address, want.Address)
	put(object, c.Recipe.Events, append([]string{}, want.Events...))
	data, _ := json.Marshal(object)
	return data
}

func contentType(encoding string) string {
	if encoding == EncodingForm {
		return "application/x-www-form-urlencoded"
	}
	return "application/json"
}

func put(object map[string]any, path string, value any) {
	names := strings.Split(path, ".")
	for _, name := range names[:len(names)-1] {
		inner, ok := object[name].(map[string]any)
		if !ok {
			inner = map[string]any{}
			object[name] = inner
		}
		object = inner
	}
	object[names[len(names)-1]] = value
}

// fieldAt reads a dotted field of a JSON value; the empty path is the value itself.
func fieldAt(value any, path string) any {
	if path == "" {
		return value
	}
	for name := range strings.SplitSeq(path, ".") {
		object, ok := value.(map[string]any)
		if !ok {
			return nil
		}
		value = object[name]
	}
	return value
}

func idText(value any) string {
	switch held := value.(type) {
	case string:
		return held
	case float64:
		return strconv.FormatFloat(held, 'f', -1, 64)
	default:
		return ""
	}
}
