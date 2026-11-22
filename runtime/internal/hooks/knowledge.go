package hooks

import (
	"context"
	"encoding/json"
	"fmt"

	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// StoreLearned stores a learned or person knowledge document as the next version of its entry and gives that
// version: the document and each of its passages carry the provenance, and the document is kept as a version once
// the driver stored it, so a failed store leaves no version pointing at a body that was never live. Agents only ever
// read knowledge, so origin run is refused, and a document about an erased subject is refused with ErrErased.
func (h *Hooked) StoreLearned(ctx context.Context, tenant string, doc kwire.Document, p Provenance) (int, error) {
	if h.knowledge == nil {
		return 0, ErrNoDriver
	}
	p, err := checked(p)
	if err != nil {
		return 0, err
	}
	if !versioned(p) {
		return 0, fmt.Errorf("%w: agents only ever read knowledge, so a stored entry is learned or a person's",
			ErrProvenance)
	}
	ref := KnowledgeRef(tenant, doc)
	defer h.lock(ref)()
	if err := h.refuseErased(ctx, tenant, doc.SubjectKind, doc.SubjectDigest); err != nil {
		return 0, err
	}
	live, err := h.versions.List(ctx, ref, 1)
	if err != nil {
		return 0, err
	}
	next := 1
	if len(live) > 0 {
		next = live[0].Version + 1
	}
	stored, err := h.storeDocument(ctx, ref, doc, p, next, 0)
	return stored.Version, err
}

// storeDocument stamps a document as a version, stores it and keeps it.
func (h *Hooked) storeDocument(ctx context.Context, ref EntryRef, doc kwire.Document, p Provenance, version,
	undoOf int,
) (Version, error) {
	doc = stampedDocument(doc, p, version)
	body, err := bodyOf(doc)
	if err != nil {
		return Version{}, err
	}
	if _, _, err := h.knowledge.StoreDocument(ctx, ref.Tenant, doc); err != nil {
		return Version{}, fmt.Errorf("the knowledge store could not store %s: %w", doc.Document, err)
	}
	kept := Version{
		Ref: ref, Version: version, Body: body, Provenance: p, SubjectKind: doc.SubjectKind,
		SubjectDigest: doc.SubjectDigest, UndoOf: undoOf, At: h.now().UTC(),
	}
	return kept, h.keep(ctx, kept)
}

// SearchWords gives the passages a words search finds that an agent may read, the waiting ones taken out before any
// ranking.
func (h *Hooked) SearchWords(ctx context.Context, s kwire.Search) ([]kwire.Passage, error) {
	if h.knowledge == nil {
		return nil, ErrNoDriver
	}
	found, err := h.knowledge.SearchWords(ctx, s)
	return readablePassages(found), err
}

// SearchMeaning gives the passages a meaning search finds that an agent may read, the waiting ones taken out before
// any ranking.
func (h *Hooked) SearchMeaning(ctx context.Context, s kwire.Search) ([]kwire.Passage, error) {
	if h.knowledge == nil {
		return nil, ErrNoDriver
	}
	found, err := h.knowledge.SearchMeaning(ctx, s)
	return readablePassages(found), err
}

func readablePassages(found []kwire.Passage) []kwire.Passage {
	if found == nil {
		return nil
	}
	readable := make([]kwire.Passage, 0, len(found))
	for _, passage := range found {
		if ReadablePassage(passage) {
			readable = append(readable, passage)
		}
	}
	return readable
}

// KnowledgeDriver gives the knowledge driver the guard hands its knowledge steps and syncs: every search hides
// waiting passages, and a document stored with a learned or person learning block is kept as a version. A driver
// that keeps re-reads beside its sets keeps them through the layer too.
func (h *Hooked) KnowledgeDriver() kwire.Driver {
	plain := knowledgeDriver{h: h}
	if keeper, keeps := h.knowledge.(ReReads); keeps {
		return reReadingDriver{knowledgeDriver: plain, ReReads: keeper}
	}
	return plain
}

// ReReads is a knowledge store that keeps the model of a set's vectors and its planned re-reads.
type ReReads interface {
	HeldModel(ctx context.Context, tenant, set string) (string, error)
	ReReadOf(ctx context.Context, tenant, set string) (store.ReRead, bool, error)
	PlanReRead(ctx context.Context, tenant string, reRead store.ReRead) error
	ForgetReRead(ctx context.Context, tenant, set string) error
	CompleteReRead(ctx context.Context, tenant, set string) error
}

type reReadingDriver struct {
	knowledgeDriver
	ReReads
}

type knowledgeDriver struct {
	h *Hooked
}

func (d knowledgeDriver) Declare() kwire.Declaration { return d.h.knowledge.Declare() }

// StoreDocument stores a synced document as it is, and a learned or person one as a version of its entry.
func (d knowledgeDriver) StoreDocument(ctx context.Context, tenant string, doc kwire.Document) (int, int, error) {
	p := documentProvenance(doc)
	if !versioned(p) {
		return d.h.knowledge.StoreDocument(ctx, tenant, doc)
	}
	if _, err := d.h.StoreLearned(ctx, tenant, doc, p); err != nil {
		return 0, 0, err
	}
	return len(doc.Passages), 0, nil
}

func (d knowledgeDriver) DeleteDocument(ctx context.Context, scope kwire.Scope, document string) (int, error) {
	return d.h.knowledge.DeleteDocument(ctx, scope, document)
}

func (d knowledgeDriver) DeleteSubject(ctx context.Context, tenant, kind, digest string) (int, error) {
	return d.h.knowledge.DeleteSubject(ctx, tenant, kind, digest)
}

func (d knowledgeDriver) SearchWords(ctx context.Context, s kwire.Search) ([]kwire.Passage, error) {
	return d.h.SearchWords(ctx, s)
}

func (d knowledgeDriver) SearchMeaning(ctx context.Context, s kwire.Search) ([]kwire.Passage, error) {
	return d.h.SearchMeaning(ctx, s)
}

func (d knowledgeDriver) ListDocuments(ctx context.Context, scope kwire.Scope) ([]kwire.DocumentRef, error) {
	return d.h.knowledge.ListDocuments(ctx, scope)
}

func (d knowledgeDriver) Count(ctx context.Context, scope kwire.Scope) (kwire.Counted, error) {
	return d.h.knowledge.Count(ctx, scope)
}

// documentOf reads a kept knowledge version's body back into its document.
func documentOf(v Version) (kwire.Document, error) {
	var doc kwire.Document
	if err := json.Unmarshal(v.Body, &doc); err != nil {
		return kwire.Document{}, fmt.Errorf("version %d of the entry cannot be read: %w", v.Version, err)
	}
	return doc, nil
}
