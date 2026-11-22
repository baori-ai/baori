package hooks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"strings"
	"sync"
	"time"

	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/memory"
	memwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// Hooked is the hooks layer itself: the one Layer around a guard's memory driver and knowledge driver, with the entry
// versions it keeps. MemoryDriver and KnowledgeDriver give the wrapped drivers the guard hands its memory and
// knowledge steps, so every agent read and write passes the layer and the stores underneath stay as they are.
type Hooked struct {
	memory    memwire.Driver
	knowledge kwire.Driver
	versions  Versions
	now       func() time.Time
	locks     [lockStripes]sync.Mutex
}

var _ Layer = (*Hooked)(nil)

// lockStripes is how many locks the writes of the layer share, one entry always taking the same lock, so two learned
// writes, approvals or undos of one entry in this guard never interleave.
const lockStripes = 64

// New gives the layer around a memory driver and a knowledge driver, either of which may be nil, keeping versions in
// versions and dating them by now.
func New(memoryDriver memwire.Driver, knowledgeDriver kwire.Driver, versions Versions, now func() time.Time) *Hooked {
	if now == nil {
		now = time.Now
	}
	return &Hooked{memory: memoryDriver, knowledge: knowledgeDriver, versions: versions, now: now}
}

// The refusals of the layer itself.
var (
	ErrNoDriver   = errors.New("the hooks layer has no driver of that family")
	ErrProvenance = errors.New("the write does not say where it came from as the hooks need")
	ErrNoList     = errors.New("these entry versions cannot list the learned entries")
)

func (h *Hooked) lock(ref EntryRef) func() {
	sum := fnv.New32a()
	_, _ = sum.Write([]byte(ref.ID()))
	held := &h.locks[sum.Sum32()%lockStripes]
	held.Lock()
	return held.Unlock
}

// erased says whether a subject was erased: its do-not-remember marker is set, so nothing about it comes back.
func (h *Hooked) erased(ctx context.Context, tenant, kind, digest string) (bool, error) {
	if h.memory == nil || kind == "" || digest == "" || digest == memory.NoSubject {
		return false, nil
	}
	return memory.Marked(ctx, h.memory, memwire.Subject{Tenant: tenant, SubjectKind: kind, SubjectDigest: digest})
}

func (h *Hooked) refuseErased(ctx context.Context, tenant, kind, digest string) error {
	marked, err := h.erased(ctx, tenant, kind, digest)
	if err != nil {
		return err
	}
	if marked {
		return ErrErased
	}
	return nil
}

// keep records a version, a version kept already being fine: it is the same live body recorded once before.
func (h *Hooked) keep(ctx context.Context, v Version) error {
	if err := h.versions.Record(ctx, v); err != nil && !errors.Is(err, ErrConflict) {
		return fmt.Errorf("the version of the entry could not be kept: %w", err)
	}
	return nil
}

// Learned gives one page of a tenant's learned entries, each as its newest version.
func (h *Hooked) Learned(ctx context.Context, tenant, set, cursor string, limit int) ([]Version, string, error) {
	lister, lists := h.versions.(interface {
		Learned(ctx context.Context, tenant, set, cursor string, limit int) ([]Version, string, error)
	})
	if !lists {
		return nil, "", ErrNoList
	}
	return lister.Learned(ctx, tenant, set, cursor, limit)
}

// memoryKey reads a memory entry's reference back into its record key.
func memoryKey(ref EntryRef) (memwire.Key, error) {
	parts := strings.SplitN(ref.Entry, "|", 3)
	if ref.Family != FamilyMemory || len(parts) != 3 || parts[0] != ref.Set {
		return memwire.Key{}, fmt.Errorf("%w: %q is not a memory entry", ErrBadRef, ref.Entry)
	}
	return memwire.Key{Tenant: ref.Tenant, Memory: parts[0], SubjectKind: parts[1], SubjectDigest: parts[2]}, nil
}

// MemoryRef gives the reference of a memory record.
func MemoryRef(key memwire.Key) EntryRef {
	return EntryRef{
		Tenant: key.Tenant, Family: FamilyMemory, Set: key.Memory,
		Entry: MemoryEntry(key.Memory, key.SubjectKind, key.SubjectDigest),
	}
}

// KnowledgeRef gives the reference of a knowledge document.
func KnowledgeRef(tenant string, doc kwire.Document) EntryRef {
	return EntryRef{Tenant: tenant, Family: FamilyKnowledge, Set: doc.Set, Entry: doc.Document}
}

func bodyOf(value any) (json.RawMessage, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("the entry body cannot be kept: %w", err)
	}
	return raw, nil
}
