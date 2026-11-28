package testenv

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// HeldFor lists the held messages that name a subject's id, with no recipient and no body, oldest first. A message
// names the id when one of its recipients is the id, or one of its body's JSON string values, at any depth, is the id
// or holds it as a whole word, all compared without case. A longer id that only contains it never matches. A message
// that does not open under this store's sealing secret is left out: a store opened under the other key reaches it.
func (s *Store) HeldFor(id string) []HeldInfo {
	needle := strings.ToLower(strings.TrimSpace(id))
	infos := []HeldInfo{}
	if needle == "" {
		return infos
	}
	files, _ := filepath.Glob(filepath.Join(s.dir, "*", "*"+heldSuffix))
	for _, file := range files {
		held, err := s.Get(strings.TrimSuffix(filepath.Base(file), heldSuffix))
		if err == nil && names(held, needle) {
			infos = append(infos, HeldInfo{ID: held.ID, At: held.At, Connection: held.Connection, Reason: held.Reason})
		}
	}
	slices.SortFunc(infos, func(a, b HeldInfo) int { return a.At.Compare(b.At) })
	return infos
}

// EraseFor deletes every held message that names a subject's id (HeldFor) and gives how many it deleted.
func (s *Store) EraseFor(id string) (int, error) {
	removed := 0
	var failed error
	for _, info := range s.HeldFor(id) {
		if err := s.Delete(info.ID); err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		removed++
	}
	return removed, failed
}

// names says whether a held message names the lower-cased id among its recipients or in its body.
func names(held Held, needle string) bool {
	same := func(recipient string) bool { return strings.EqualFold(strings.TrimSpace(recipient), needle) }
	if slices.ContainsFunc(held.Recipients, same) {
		return true
	}
	var body any
	if err := json.Unmarshal(held.Message, &body); err != nil {
		return holdsWord(string(held.Message), needle)
	}
	return bodyNames(body, needle)
}

// bodyNames says whether a decoded JSON value holds the id as a whole string value or a whole word in one, at any
// depth, the way the other erase parts match a whole value.
func bodyNames(value any, needle string) bool {
	switch v := value.(type) {
	case string:
		return holdsWord(v, needle)
	case []any:
		return slices.ContainsFunc(v, func(item any) bool { return bodyNames(item, needle) })
	case map[string]any:
		for _, item := range v {
			if bodyNames(item, needle) {
				return true
			}
		}
	}
	return false
}

// holdsWord says whether text is the id or holds it as one whole word, split at spaces and the marks around an
// address, compared without case: "ann" is a word of "for Ann, today" and never of "joanne@example.com".
func holdsWord(text, needle string) bool {
	if strings.EqualFold(strings.TrimSpace(text), needle) {
		return true
	}
	words := strings.FieldsFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune(`,;:<>()[]{}"'`, r)
	})
	return slices.ContainsFunc(words, func(word string) bool {
		return strings.EqualFold(strings.TrimRight(word, ".!?"), needle)
	})
}
