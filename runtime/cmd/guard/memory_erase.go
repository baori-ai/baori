package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	memorywire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

// eraseSaltEnv is the secret an erase receipt fingerprints a subject with. Unset, the guard refuses every erase.
const eraseSaltEnv = "BAORI_ERASE_SALT"

// saltGated is a memory driver whose subject erase refuses while the erase salt is unset. The erase removes nothing
// before it removes the subject's memory records, so the refusal comes before anything is erased.
type saltGated struct {
	memorywire.Driver
	salt func() string
}

// DeleteSubject removes the subject's records once the erase salt is set.
func (d saltGated) DeleteSubject(ctx context.Context, subject memorywire.Subject) (int, error) {
	if d.salt() == "" {
		return 0, fmt.Errorf("%w: %s is not set, so nothing was erased; the operator sets it to a secret of their "+
			"own on the guard, then the erase is asked again", subjects.ErrNoSalt, eraseSaltEnv)
	}
	return d.Driver.DeleteSubject(ctx, subject)
}

// saltGatedMemory is the memory store the subject service erases through: the engine's store with its driver gated
// on the erase salt, read through the secrets reader on each erase.
func saltGatedMemory(s serving, memory *memorystep.Store) *memorystep.Store {
	if memory == nil || memory.Driver == nil {
		return memory
	}
	salt := func() string {
		withSecrets(&s)
		return s.secrets.Env(eraseSaltEnv)
	}
	return &memorystep.Store{
		Driver: saltGated{Driver: memory.Driver, salt: salt}, Name: memory.Name, Key: memory.Key,
		Sealer: memory.Sealer, Real: memory.Real, Durable: memory.Durable, NoDriver: memory.NoDriver,
	}
}

// previousKeyPart names the memory records digested under a memory key other than the one the guard read at start.
const previousKeyPart = "memory records under the previous key"

// olderKeysSentence tells the person who erased that records under keys older than the previous one were not matched.
const olderKeysSentence = "Memory records written under a memory key older than BAORI_MEMORY_KEY_PREVIOUS cannot be " +
	"matched by this erase and may remain. To reach them, set that older key as BAORI_MEMORY_KEY_PREVIOUS and erase " +
	"the subject again."

// previousKeyRecords is the memory records of a subject digested under the memory key read now and under
// BAORI_MEMORY_KEY_PREVIOUS, where either differs from the key the guard digests under, so an erase after a rotation
// and a restart still finds them. Keys older than the previous one stay out of reach (olderKeysSentence).
type previousKeyRecords struct {
	driver memorywire.Driver
	start  []byte
	keys   memoryrules.Rotation
}

// Name names the part.
func (previousKeyRecords) Name() string { return previousKeyPart }

// Note is the sentence every erase answer carries about the keys this part cannot reach.
func (previousKeyRecords) Note() string { return olderKeysSentence }

func (p previousKeyRecords) subjects(ctx context.Context, tenant, kind string) ([]memorywire.Subject, error) {
	id, asked := subjects.AskedID(ctx)
	if !asked {
		return nil, nil
	}
	current, previous, err := p.keys()
	if err != nil {
		return nil, err
	}
	found := []memorywire.Subject{}
	for _, key := range [][]byte{current, previous} {
		if len(key) > 0 && !bytes.Equal(key, p.start) {
			found = append(found, memorywire.Subject{
				Tenant: tenant, SubjectKind: kind, SubjectDigest: memoryrules.Digest(key, kind, id),
			})
		}
	}
	return found, nil
}

// Show lists the subject's records under the other keys by memory and written time, never a field.
func (p previousKeyRecords) Show(ctx context.Context, tenant, kind, _ string) ([]map[string]any, error) {
	found, err := p.subjects(ctx, tenant, kind)
	shown := []map[string]any{}
	for _, subject := range found {
		records, listErr := p.driver.ListSubject(ctx, subject)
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
func (p previousKeyRecords) Erase(ctx context.Context, tenant, kind, _ string) (int, error) {
	found, err := p.subjects(ctx, tenant, kind)
	removed := 0
	for _, subject := range found {
		count, deleteErr := p.driver.DeleteSubject(ctx, subject)
		removed, err = removed+count, errors.Join(err, deleteErr)
	}
	return removed, err
}

// registerPreviousKey registers the records under the previous key with every subject erase on a live guard keyed by
// BAORI_MEMORY_KEY, and takes them out on any other guard.
func registerPreviousKey(s serving, memory *memorystep.Store) {
	if !liveKeyed(s) || memory == nil || memory.Driver == nil {
		subjects.Unregister(previousKeyPart)
		return
	}
	subjects.Register(previousKeyRecords{
		driver: memory.Driver, start: memory.Key,
		keys: liveRotation(s, func(k memoryrules.Keys) []byte { return k.Digest }),
	})
}
