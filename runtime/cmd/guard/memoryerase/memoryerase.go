// Package memoryerase is what a guard's subject erase adds over the memory driver: the refusal while the erase salt
// is unset, and the records digested under a memory key other than the one the guard read at start.
package memoryerase

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"

	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	memorywire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

// SaltEnv is the secret an erase receipt fingerprints a subject with. Unset, the guard refuses every erase.
const SaltEnv = "BAORI_ERASE_SALT"

// SaltGated is a memory driver whose subject erase refuses while the erase salt is unset. The erase removes nothing
// before it removes the subject's memory records, so the refusal comes before anything is erased.
type SaltGated struct {
	memorywire.Driver
	Salt func() string
}

// DeleteSubject removes the subject's records once the erase salt is set.
func (d SaltGated) DeleteSubject(ctx context.Context, subject memorywire.Subject) (int, error) {
	if d.Salt() == "" {
		return 0, fmt.Errorf("%w: %s is not set, so nothing was erased; the operator sets it to a secret of their "+
			"own on the guard, then the erase is asked again", subjects.ErrNoSalt, SaltEnv)
	}
	return d.Driver.DeleteSubject(ctx, subject)
}

// PreviousKeyPart names the memory records digested under a memory key other than the one the guard read at start.
const PreviousKeyPart = "memory records under the previous key"

// OlderKeysSentence tells the person who erased that records under keys older than the previous one were not matched.
const OlderKeysSentence = "Memory records written under a memory key older than BAORI_MEMORY_KEY_PREVIOUS that " +
	"BAORI_MEMORY_KEYS_OLDER does not list cannot be matched by this erase and may remain. To reach them, add that " +
	"key to the comma separated list in BAORI_MEMORY_KEYS_OLDER and erase the subject again."

// PreviousKeyRecords is the memory records of a subject digested under the memory key read now and under
// BAORI_MEMORY_KEY_PREVIOUS and each key of BAORI_MEMORY_KEYS_OLDER, where it differs from the key the guard digests
// under, so an erase after rotations and a restart still finds them. Keys outside those stay out of reach
// (OlderKeysSentence).
type PreviousKeyRecords struct {
	Driver memorywire.Driver
	Start  []byte
	Keys   memoryrules.Rotation
	// Older gives the digest keys of BAORI_MEMORY_KEYS_OLDER; nil reads none.
	Older func() ([][]byte, error)
	// Rotated gives the subject as digested under each memory key the key store keeps, the keys its rotation made
	// too (rotation.Subjects); nil reads none.
	Rotated func(ctx context.Context, tenant, kind, id string) ([]memorywire.Subject, error)
}

// Name names the part.
func (PreviousKeyRecords) Name() string { return PreviousKeyPart }

// Note is the sentence every erase answer carries about the keys this part cannot reach.
func (PreviousKeyRecords) Note() string { return OlderKeysSentence }

func (p PreviousKeyRecords) subjects(ctx context.Context, tenant, kind string) ([]memorywire.Subject, error) {
	id, asked := subjects.AskedID(ctx)
	if !asked {
		return nil, nil
	}
	current, previous, err := p.Keys()
	if err != nil {
		return nil, err
	}
	keys := [][]byte{current, previous}
	if p.Older != nil {
		older, err := p.Older()
		if err != nil {
			return nil, err
		}
		keys = append(keys, older...)
	}
	found, seen := []memorywire.Subject{}, [][]byte{p.Start}
	for _, key := range keys {
		if len(key) == 0 || slices.ContainsFunc(seen, func(k []byte) bool { return bytes.Equal(k, key) }) {
			continue
		}
		seen = append(seen, key)
		digest, err := memoryrules.Digest(key, kind, id)
		if err != nil {
			return nil, err
		}
		found = append(found, memorywire.Subject{Tenant: tenant, SubjectKind: kind, SubjectDigest: digest})
	}
	return p.withRotated(ctx, found, tenant, kind, id)
}

// withRotated adds the subject under each key store memory key, each digest once and never the start key's.
func (p PreviousKeyRecords) withRotated(ctx context.Context, found []memorywire.Subject, tenant, kind, id string) (
	[]memorywire.Subject, error,
) {
	if p.Rotated == nil {
		return found, nil
	}
	rotated, err := p.Rotated(ctx, tenant, kind, id)
	if err != nil {
		return found, err
	}
	startDigest, err := memoryrules.Digest(p.Start, kind, id)
	if err != nil {
		return found, err
	}
	start := memorywire.Subject{Tenant: tenant, SubjectKind: kind, SubjectDigest: startDigest}
	for _, subject := range rotated {
		if subject != start && !slices.Contains(found, subject) {
			found = append(found, subject)
		}
	}
	return found, nil
}

// Show lists the subject's records under the other keys by memory and written time, never a field.
func (p PreviousKeyRecords) Show(ctx context.Context, tenant, kind, _ string) ([]map[string]any, error) {
	found, err := p.subjects(ctx, tenant, kind)
	shown := []map[string]any{}
	for _, subject := range found {
		records, listErr := p.Driver.ListSubject(ctx, subject)
		err = errors.Join(err, listErr)
		for _, record := range records {
			if record.Key.Memory != memoryrules.MarkerMemory {
				shown = append(shown, map[string]any{"memory": record.Key.Memory, "written": record.Body.Envelope.Written})
			}
		}
	}
	return shown, err
}

// Erase removes the subject's records under the other keys.
func (p PreviousKeyRecords) Erase(ctx context.Context, tenant, kind, _ string) (int, error) {
	found, err := p.subjects(ctx, tenant, kind)
	removed := 0
	for _, subject := range found {
		count, deleteErr := p.Driver.DeleteSubject(ctx, subject)
		removed, err = removed+count, errors.Join(err, deleteErr)
	}
	return removed, err
}
