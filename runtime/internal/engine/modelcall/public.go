package modelcall

import "encoding/json"

// Public says whether an AI step's answer may be streamed live: its output schema marks no field with a data class
// other than public. A schema that cannot be read is never public.
func Public(schema json.RawMessage) bool {
	if len(schema) == 0 {
		return true
	}
	var held any
	if json.Unmarshal(schema, &held) != nil {
		return false
	}
	return onlyPublic(held)
}

func onlyPublic(value any) bool {
	switch held := value.(type) {
	case map[string]any:
		return fieldsPublic(held)
	case []any:
		for _, inner := range held {
			if !onlyPublic(inner) {
				return false
			}
		}
	}
	return true
}

func fieldsPublic(fields map[string]any) bool {
	for key, inner := range fields {
		if (key == "dataClass" && inner != "public") || !onlyPublic(inner) {
			return false
		}
	}
	return true
}
