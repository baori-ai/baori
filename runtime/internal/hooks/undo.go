package hooks

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	memwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// Approve turns a waiting entry into an approved one as a new version, approved by the person named, so it becomes
// readable. An entry that is not waiting is ErrConflict.
func (h *Hooked) Approve(ctx context.Context, ref EntryRef, approver string) (Version, error) {
	return h.change(ctx, ref, approver, func(live Version) (json.RawMessage, Provenance, int, error) {
		if live.Provenance.State != StateWaiting {
			return nil, Provenance{}, 0, fmt.Errorf("%w: the entry is not waiting", ErrConflict)
		}
		p := live.Provenance
		p.State, p.ApprovedBy = StateApproved, approver
		return live.Body, p, 0, nil
	})
}

// SwitchOff makes an entry unreadable again as a new version, its state back to waiting, so nothing is deleted and an
// undo or an approval turns it on again.
func (h *Hooked) SwitchOff(ctx context.Context, ref EntryRef, by string) (Version, error) {
	return h.change(ctx, ref, by, func(live Version) (json.RawMessage, Provenance, int, error) {
		p := live.Provenance
		p.State = StateWaiting
		return live.Body, p, 0, nil
	})
}

// Undo writes the version before the live one back as a new version, so an undo is itself undone by the next undo
// and never walks back two steps. An entry at its first version is ErrFirstVersion, and an erased one ErrErased.
func (h *Hooked) Undo(ctx context.Context, ref EntryRef, by string) (Version, error) {
	return h.change(ctx, ref, by, func(live Version) (json.RawMessage, Provenance, int, error) {
		if live.Version <= 1 {
			return nil, Provenance{}, 0, ErrFirstVersion
		}
		earlier, kept, err := h.versions.Get(ctx, ref, live.Version-1)
		if err != nil {
			return nil, Provenance{}, 0, err
		}
		if !kept {
			return nil, Provenance{}, 0, fmt.Errorf("%w: version %d of the entry is no longer kept", ErrNoEntry,
				live.Version-1)
		}
		return earlier.Body, earlier.Provenance, earlier.Version, nil
	})
}

// changeOf gives the body, provenance and restored version a change writes over the live version.
type changeOf func(live Version) (json.RawMessage, Provenance, int, error)

// change writes one new version of an entry under the entry's lock, named by the person who made it.
func (h *Hooked) change(ctx context.Context, ref EntryRef, by string, next changeOf) (Version, error) {
	if strings.TrimSpace(by) == "" {
		return Version{}, fmt.Errorf("%w: a change of an entry names the person who made it", ErrProvenance)
	}
	defer h.lock(ref)()
	switch ref.Family {
	case FamilyMemory:
		return h.changeMemory(ctx, ref, next)
	case FamilyKnowledge:
		return h.changeKnowledge(ctx, ref, next)
	default:
		return Version{}, ErrBadRef
	}
}

func (h *Hooked) changeMemory(ctx context.Context, ref EntryRef, next changeOf) (Version, error) {
	key, err := memoryKey(ref)
	if err != nil {
		return Version{}, err
	}
	if h.memory == nil {
		return Version{}, ErrNoDriver
	}
	record, err := h.liveRecord(ctx, key)
	if err != nil {
		return Version{}, err
	}
	live, err := h.liveVersion(ref, record)
	if err != nil {
		return Version{}, err
	}
	body, p, undoOf, err := next(live)
	if err != nil {
		return Version{}, err
	}
	var restored memwire.Body
	if err := json.Unmarshal(body, &restored); err != nil {
		return Version{}, fmt.Errorf("the entry body cannot be read: %w", err)
	}
	restored.Envelope = stampedEnvelope(restored.Envelope, p, record.Version+1)
	put := memwire.Put{Key: key, Expected: record.Version, Expires: record.Expires, Body: restored}
	result, written, err := h.putVersioned(ctx, ref, record, true, put, p, undoOf)
	if err == nil && result.Outcome != memwire.OutcomeStored {
		err = fmt.Errorf("%w: another writer stored version %d first", ErrConflict, result.Version)
	}
	return written, err
}

func (h *Hooked) changeKnowledge(ctx context.Context, ref EntryRef, next changeOf) (Version, error) {
	if h.knowledge == nil {
		return Version{}, ErrNoDriver
	}
	live, err := h.versions.List(ctx, ref, 1)
	if err != nil {
		return Version{}, err
	}
	if len(live) == 0 {
		return Version{}, fmt.Errorf("%w: %s", ErrNoEntry, ref.Entry)
	}
	if err := h.refuseErased(ctx, ref.Tenant, live[0].SubjectKind, live[0].SubjectDigest); err != nil {
		return Version{}, err
	}
	body, p, undoOf, err := next(live[0])
	if err != nil {
		return Version{}, err
	}
	doc, err := documentOf(Version{Version: undoOf, Body: body})
	if err != nil {
		return Version{}, err
	}
	return h.storeDocument(ctx, ref, doc, p, live[0].Version+1, undoOf)
}

// liveRecord is the stored record of a memory entry, refusing an erased subject's with ErrErased and a missing one
// with ErrNoEntry.
func (h *Hooked) liveRecord(ctx context.Context, key memwire.Key) (memwire.Record, error) {
	if err := h.refuseErased(ctx, key.Tenant, key.SubjectKind, key.SubjectDigest); err != nil {
		return memwire.Record{}, err
	}
	record, found, err := h.memory.Get(ctx, key)
	if err == nil && !found {
		err = fmt.Errorf("%w: %s|%s|%s", ErrNoEntry, key.Memory, key.SubjectKind, key.SubjectDigest)
	}
	return record, err
}
