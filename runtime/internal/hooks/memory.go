package hooks

import (
	"context"
	"encoding/json"
	"fmt"

	memwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// Get gives a memory record as an agent may read it: a waiting record is absent, though it keeps its version so a
// write after it is a fair compare-and-set.
func (h *Hooked) Get(ctx context.Context, key memwire.Key) (memwire.Record, bool, error) {
	if h.memory == nil {
		return memwire.Record{}, false, ErrNoDriver
	}
	record, found, err := h.memory.Get(ctx, key)
	if err != nil || !found || Readable(record.Body.Envelope.Learning) {
		return record, found, err
	}
	return memwire.Record{Key: record.Key, Version: record.Version}, false, nil
}

// Put stores a memory record carrying its provenance. A learned or person write is a version: the body it replaces is
// kept under the expected version before the put, only when that body is still the live one, and the body it stores
// under the version the put gives after, so a lost race or a failed put leaves no version pointing at a body that was
// never live. A write about an erased subject is refused with ErrErased.
func (h *Hooked) Put(ctx context.Context, put memwire.Put, p Provenance) (memwire.PutResult, error) {
	if h.memory == nil {
		return memwire.PutResult{}, ErrNoDriver
	}
	p, err := checked(p)
	if err != nil {
		return memwire.PutResult{}, err
	}
	if !versioned(p) {
		put.Body.Envelope = stampedEnvelope(put.Body.Envelope, p, 0)
		return h.memory.PutIfVersion(ctx, put)
	}
	ref := MemoryRef(put.Key)
	defer h.lock(ref)()
	if err := h.refuseErased(ctx, put.Key.Tenant, put.Key.SubjectKind, put.Key.SubjectDigest); err != nil {
		return memwire.PutResult{}, err
	}
	live, found, err := h.memory.Get(ctx, put.Key)
	if err != nil {
		return memwire.PutResult{}, err
	}
	if live.Version != put.Expected {
		return memwire.PutResult{Outcome: memwire.OutcomeConflict, Version: live.Version}, nil
	}
	put.Body.Envelope = stampedEnvelope(put.Body.Envelope, p, put.Expected+1)
	result, _, err := h.putVersioned(ctx, ref, live, found, put, p, 0)
	return result, err
}

// putVersioned keeps the live body under its version, puts, and keeps the stored body under the version the put gave.
func (h *Hooked) putVersioned(ctx context.Context, ref EntryRef, live memwire.Record, found bool, put memwire.Put,
	p Provenance, undoOf int,
) (memwire.PutResult, Version, error) {
	body, err := bodyOf(put.Body)
	if err != nil {
		return memwire.PutResult{}, Version{}, err
	}
	if found {
		if err := h.keepRecord(ctx, ref, live); err != nil {
			return memwire.PutResult{}, Version{}, err
		}
	}
	result, err := h.memory.PutIfVersion(ctx, put)
	if err != nil || result.Outcome != memwire.OutcomeStored {
		return result, Version{}, err
	}
	stored := h.versionOf(ref, put.Key, result.Version, body, p, undoOf)
	return result, stored, h.keep(ctx, stored)
}

func (h *Hooked) versionOf(ref EntryRef, key memwire.Key, version int, body json.RawMessage, p Provenance,
	undoOf int,
) Version {
	return Version{
		Ref: ref, Version: version, Body: body, Provenance: p, SubjectKind: key.SubjectKind,
		SubjectDigest: key.SubjectDigest, UndoOf: undoOf, At: h.now().UTC(),
	}
}

// liveVersion is a stored record as a version, with the provenance its envelope carries.
func (h *Hooked) liveVersion(ref EntryRef, record memwire.Record) (Version, error) {
	body, err := bodyOf(record.Body)
	return h.versionOf(ref, record.Key, record.Version, body, ProvenanceOf(record.Body.Envelope), 0), err
}

func (h *Hooked) keepRecord(ctx context.Context, ref EntryRef, record memwire.Record) error {
	live, err := h.liveVersion(ref, record)
	if err != nil {
		return err
	}
	return h.keep(ctx, live)
}

// MemoryDriver gives the memory driver the guard hands its memory steps: every read hides waiting records, and every
// write is stamped with its provenance, an agent's as origin run.
func (h *Hooked) MemoryDriver() memwire.Driver {
	return memoryDriver{h: h}
}

type memoryDriver struct {
	h *Hooked
}

func (d memoryDriver) Declare() memwire.Declaration { return d.h.memory.Declare() }

func (d memoryDriver) Get(ctx context.Context, key memwire.Key) (memwire.Record, bool, error) {
	return d.h.Get(ctx, key)
}

// PutIfVersion stamps a write that carries no learned or person provenance as an agent's, origin run.
func (d memoryDriver) PutIfVersion(ctx context.Context, put memwire.Put) (memwire.PutResult, error) {
	envelope := put.Body.Envelope
	if envelope.Learning == nil {
		return d.h.Put(ctx, put, RunProvenance(envelope))
	}
	return d.h.Put(ctx, put, ProvenanceOf(envelope))
}

func (d memoryDriver) Delete(ctx context.Context, key memwire.Key) (int, error) {
	return d.h.memory.Delete(ctx, key)
}

func (d memoryDriver) DeleteSubject(ctx context.Context, subject memwire.Subject) (int, error) {
	return d.h.memory.DeleteSubject(ctx, subject)
}

// ListSubject gives the records about a subject an agent may read.
func (d memoryDriver) ListSubject(ctx context.Context, subject memwire.Subject) ([]memwire.Record, error) {
	found, err := d.h.memory.ListSubject(ctx, subject)
	if err != nil {
		return nil, fmt.Errorf("listing the subject's records: %w", err)
	}
	readable := make([]memwire.Record, 0, len(found))
	for _, record := range found {
		if Readable(record.Body.Envelope.Learning) {
			readable = append(readable, record)
		}
	}
	return readable, nil
}

func (d memoryDriver) ScanExpired(ctx context.Context, scan memwire.Scan) ([]memwire.Key, error) {
	return d.h.memory.ScanExpired(ctx, scan)
}

func (d memoryDriver) Count(ctx context.Context, of memwire.CountOf) (int, error) {
	return d.h.memory.Count(ctx, of)
}

// ScanRelock gives the re-lock sweep its page as the store holds it, waiting records too: a sealed value is moved to
// the newest memory key whatever its learning state.
func (d memoryDriver) ScanRelock(ctx context.Context, scan memwire.RelockScan) (memwire.RelockPage, error) {
	return d.h.memory.ScanRelock(ctx, scan)
}
