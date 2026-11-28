// Package records erases one person's records from a folder of JSON files on the server, record by record (I32). A
// file is one record when it holds a JSON object, a list of records when it holds a JSON array, and one record per line
// when it holds JSON lines. Only the records a Match names are removed: a file keeps every other record and is
// removed only when nothing is left. A file that is not JSON is never read as a record and never touched.
package records

import (
	"bytes"
	"encoding/json"
	"slices"
)

// Match reports whether one decoded record names the person.
type Match func(record any) bool

// Holding is a Match: a record names the person when one of its string values, at any depth, equals one of the
// values exactly. A value is a salted digest or a fingerprint, never the person's own id, so a short id such as 1 or
// production can never match an unrelated field. Empty values are dropped; with none left nothing matches.
func Holding(values ...string) Match {
	values = slices.DeleteFunc(slices.Clone(values), func(v string) bool { return v == "" })
	return func(record any) bool {
		return len(values) > 0 && holds(record, values)
	}
}

// OnRuns is a Match: a record names the person when its run or run_id field is one of the person's runs.
func OnRuns(runs ...string) Match {
	return func(record any) bool {
		fields, ok := record.(map[string]any)
		if !ok {
			return false
		}
		for _, name := range []string{"run", "run_id"} {
			if run, ok := fields[name].(string); ok && run != "" && slices.Contains(runs, run) {
				return true
			}
		}
		return false
	}
}

// Either is a Match that names a record when one of the matches does.
func Either(matches ...Match) Match {
	return func(record any) bool {
		return slices.ContainsFunc(matches, func(m Match) bool { return m(record) })
	}
}

// holds reports whether a decoded JSON value holds one of the values as a whole string, at any depth.
func holds(value any, values []string) bool {
	switch v := value.(type) {
	case string:
		return slices.Contains(values, v)
	case []any:
		return slices.ContainsFunc(v, func(item any) bool { return holds(item, values) })
	case map[string]any:
		for _, item := range v {
			if holds(item, values) {
				return true
			}
		}
	}
	return false
}

// Erase removes from a file's bytes every record match names. It gives the bytes to keep (nil when nothing is left,
// so the file goes), how many records it removed, and false for bytes that are not JSON, which are left alone.
func Erase(raw []byte, match Match) ([]byte, int, bool) {
	var value any
	if json.Unmarshal(raw, &value) == nil {
		return eraseValue(raw, value, match)
	}
	return eraseLines(raw, match)
}

// eraseValue erases a file that is one JSON value: an array is a list of records, any other value one record.
func eraseValue(raw []byte, value any, match Match) ([]byte, int, bool) {
	list, isList := value.([]any)
	if !isList {
		if match(value) {
			return nil, 1, true
		}
		return raw, 0, true
	}
	kept := slices.DeleteFunc(slices.Clone(list), match)
	removed := len(list) - len(kept)
	switch {
	case removed == 0:
		return raw, 0, true
	case len(kept) == 0:
		return nil, removed, true
	}
	out, err := json.Marshal(kept)
	return out, removed, err == nil
}

// eraseLines erases a file of JSON lines, one record a line. A line that is not JSON makes the file not JSON.
func eraseLines(raw []byte, match Match) ([]byte, int, bool) {
	var kept [][]byte
	removed := 0
	for line := range bytes.Lines(raw) {
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) == 0 {
			continue
		}
		var record any
		if json.Unmarshal(trimmed, &record) != nil {
			return raw, 0, false
		}
		if match(record) {
			removed++
			continue
		}
		kept = append(kept, append(slices.Clone(trimmed), '\n'))
	}
	if len(kept) == 0 && removed > 0 {
		return nil, removed, true
	}
	return bytes.Join(kept, nil), removed, true
}
