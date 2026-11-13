package memory

import (
	"context"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// MarkerMemory is the reserved memory name the do-not-remember marker is kept under. No class can take it, since a
// memory name has no dot.
const MarkerMemory = "baori.do-not-remember"

// markerKey is the key of a subject's marker. It holds only the digest, no field and no id (rule 14).
func markerKey(tenant, kind, digest string) wire.Key {
	return wire.Key{Tenant: tenant, Memory: MarkerMemory, SubjectKind: kind, SubjectDigest: digest}
}

// Mark sets the do-not-remember marker on a subject, so an erased subject is not remembered again.
func Mark(ctx context.Context, driver wire.Driver, subject wire.Subject, now time.Time) error {
	key := markerKey(subject.Tenant, subject.SubjectKind, subject.SubjectDigest)
	if _, found, err := driver.Get(ctx, key); err != nil || found {
		return markerFailed(err)
	}
	body := wire.Body{Fields: map[string]any{}, Envelope: wire.Envelope{
		Written: now.UTC(), Trust: map[string]string{}, Ops: []string{},
	}}
	_, err := driver.PutIfVersion(ctx, wire.Put{Key: key, Body: body})
	return markerFailed(err)
}

// Marked tells whether a subject carries the do-not-remember marker. A remember about a marked subject writes nothing.
func Marked(ctx context.Context, driver wire.Driver, subject wire.Subject) (bool, error) {
	_, found, err := driver.Get(ctx, markerKey(subject.Tenant, subject.SubjectKind, subject.SubjectDigest))
	if err != nil {
		return false, markerFailed(err)
	}
	return found, nil
}

func markerFailed(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("the memory store could not read or set the do-not-remember marker: %w", err)
}
