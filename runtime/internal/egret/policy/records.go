package policy

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The records kept beside the policies: one break glass record per use, named after the policy it installed, and the
// audit log of the chain as JSON lines.
const (
	glassSuffix = ".break-glass.json"
	auditName   = "audit.jsonl"
)

// glassRecord is what the store keeps of one break glass: when it ran, the policy it installed, until when
// production is refused, and how many devices of the old policy were warned. It holds no key, label or person.
type glassRecord struct {
	At           time.Time `json:"at"`
	Digest       string    `json:"digest"`
	BlockedUntil time.Time `json:"blocked_until"`
	Warned       int       `json:"warned"`
}

// RecordGlass writes the record of one break glass beside the policy it installed, write-once.
func (s *Store) RecordGlass(glass Glass, at time.Time) error {
	record := glassRecord{
		At: at.UTC(), Digest: glass.Signed.Digest, BlockedUntil: glass.BlockedUntil.UTC(), Warned: len(glass.Warned),
	}
	raw, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("encoding the break glass record: %w", err)
	}
	return writeOnce(filepath.Join(s.dir, nameOf(glass.Policy.Sequence, glass.Signed.Digest)+glassSuffix), raw)
}

// HeldUntil is the latest instant any break glass refuses production until, and the zero time when break glass never
// ran.
func (s *Store) HeldUntil() (time.Time, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return time.Time{}, fmt.Errorf("listing the policy folder: %w", err)
	}
	var until time.Time
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), glassSuffix) {
			continue
		}
		record, err := s.readGlass(entry.Name())
		if err != nil {
			return time.Time{}, err
		}
		if record.BlockedUntil.After(until) {
			until = record.BlockedUntil
		}
	}
	return until, nil
}

func (s *Store) readGlass(name string) (glassRecord, error) {
	raw, err := s.readFile(name)
	if err != nil {
		return glassRecord{}, fmt.Errorf("reading the break glass record %s: %w", name, err)
	}
	var record glassRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		return glassRecord{}, fmt.Errorf("the break glass record %s does not read; restore it from a backup: %w",
			name, err)
	}
	return record, nil
}

// OpenAudit opens the chain's audit log beside the policies for appending, so a chain.AuditLog writes to it. The
// caller closes it.
func (s *Store) OpenAudit() (*os.File, error) {
	file, err := os.OpenFile(filepath.Join(s.dir, auditName), os.O_WRONLY|os.O_CREATE|os.O_APPEND, fileMode)
	if err != nil {
		return nil, fmt.Errorf("opening the audit log: %w", err)
	}
	return file, nil
}
