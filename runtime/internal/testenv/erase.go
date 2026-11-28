package testenv

import (
	"bytes"
	"errors"
	"path/filepath"
	"slices"
	"strings"
)

// HeldFor lists the held messages that name a subject's id, with no recipient and no body, oldest first. A message
// names the id when one of its recipients is the id or its body holds it, both compared without case. A message that
// does not open under this store's sealing secret is left out: a store opened under the other key reaches it.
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
	return slices.ContainsFunc(held.Recipients, same) || bytes.Contains(bytes.ToLower(held.Message), []byte(needle))
}
