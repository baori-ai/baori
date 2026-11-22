// Package applytest is an in-memory hooks layer for the tests of apply and rewrite: learned knowledge documents and
// memory records, each write a kept version with one-step undo, connected documents that are never learned, and a
// switch that makes a chosen write fail, so a test can show a write that fails leaving its entry waiting.
package applytest

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/hooks"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/learning/rewrite"
	memwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// ErrWriteFailed is the failure a write chosen to fail gives.
var ErrWriteFailed = errors.New("the store refused the write")

// StateOff is the state of a learned entry switched off.
const StateOff = "off"

// entry is one entry's history: every version, newest last, and whether it is a connected document.
type entry struct {
	versions  []hooks.Version
	connected bool
}

// Layer is a hooks.Layer and a rewrite.Reader held in this process.
type Layer struct {
	mu      sync.Mutex
	entries map[hooks.EntryRef]*entry
	order   []hooks.EntryRef
	// FailStore makes the store of these document ids fail.
	FailStore map[string]bool
	// FailApprove makes the approval of these entries (document ids or memory entries) fail.
	FailApprove map[string]bool
}

var (
	_ hooks.Layer    = (*Layer)(nil)
	_ rewrite.Reader = (*Layer)(nil)
)

// New gives an empty layer.
func New() *Layer {
	return &Layer{entries: map[hooks.EntryRef]*entry{}, FailStore: map[string]bool{}, FailApprove: map[string]bool{}}
}

// Connect keeps a connected document, which the layer never versions and a rewrite must never touch.
func (l *Layer) Connect(tenant, set, id, text string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	ref := hooks.EntryRef{Tenant: tenant, Family: hooks.FamilyKnowledge, Set: set, Entry: id}
	body, _ := json.Marshal(kwire.Document{Set: set, Document: id, Passages: []kwire.Passage{{Text: text}}})
	l.entries[ref] = &entry{connected: true, versions: []hooks.Version{{Ref: ref, Version: 1, Body: body}}}
	l.order = append(l.order, ref)
}

func (l *Layer) record(ref hooks.EntryRef, body json.RawMessage, p hooks.Provenance) hooks.Version {
	held, found := l.entries[ref]
	if !found {
		held = &entry{}
		l.entries[ref] = held
		l.order = append(l.order, ref)
	}
	v := hooks.Version{Ref: ref, Version: len(held.versions) + 1, Body: body, Provenance: p}
	held.versions = append(held.versions, v)
	return v
}

func (l *Layer) latest(ref hooks.EntryRef) (hooks.Version, bool) {
	held, found := l.entries[ref]
	if !found {
		return hooks.Version{}, false
	}
	return held.versions[len(held.versions)-1], true
}

// StoreLearned keeps a learned document as a new version with its provenance.
func (l *Layer) StoreLearned(_ context.Context, tenant string, doc kwire.Document, p hooks.Provenance) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.FailStore[doc.Document] {
		return 0, ErrWriteFailed
	}
	ref := hooks.EntryRef{Tenant: tenant, Family: hooks.FamilyKnowledge, Set: doc.Set, Entry: doc.Document}
	if held, found := l.entries[ref]; found && held.connected {
		return 0, hooks.ErrConflict
	}
	body, _ := json.Marshal(doc)
	return l.record(ref, body, p).Version, nil
}

// Get gives a memory record as its latest version holds it.
func (l *Layer) Get(_ context.Context, key memwire.Key) (memwire.Record, bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	v, found := l.latest(memoryRef(key))
	if !found {
		return memwire.Record{}, false, nil
	}
	var body memwire.Body
	_ = json.Unmarshal(v.Body, &body)
	return memwire.Record{Key: key, Version: v.Version, Body: body}, true, nil
}

func memoryRef(key memwire.Key) hooks.EntryRef {
	return hooks.EntryRef{
		Tenant: key.Tenant, Family: hooks.FamilyMemory, Set: key.Memory,
		Entry: hooks.MemoryEntry(key.Memory, key.SubjectKind, key.SubjectDigest),
	}
}

// Put keeps a memory record as a new version while its version is still the one expected.
func (l *Layer) Put(_ context.Context, put memwire.Put, p hooks.Provenance) (memwire.PutResult, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	ref := memoryRef(put.Key)
	if l.FailStore[ref.Entry] {
		return memwire.PutResult{}, ErrWriteFailed
	}
	if v, _ := l.latest(ref); v.Version != put.Expected {
		return memwire.PutResult{Outcome: "conflict", Version: v.Version}, nil
	}
	body, _ := json.Marshal(put.Body)
	return memwire.PutResult{Outcome: "stored", Version: l.record(ref, body, p).Version}, nil
}

func (l *Layer) restate(ref hooks.EntryRef, state, by string) (hooks.Version, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	v, found := l.latest(ref)
	if !found || l.entries[ref].connected {
		return hooks.Version{}, hooks.ErrNoEntry
	}
	if l.FailApprove[ref.Entry] {
		return hooks.Version{}, ErrWriteFailed
	}
	p := v.Provenance
	p.State = state
	if state == hooks.StateApproved {
		p.ApprovedBy = by
	}
	return l.record(ref, v.Body, p), nil
}

// Approve turns a waiting entry approved, as a new version.
func (l *Layer) Approve(_ context.Context, ref hooks.EntryRef, approver string) (hooks.Version, error) {
	return l.restate(ref, hooks.StateApproved, approver)
}

// SwitchOff turns an entry off, as a new version.
func (l *Layer) SwitchOff(_ context.Context, ref hooks.EntryRef, by string) (hooks.Version, error) {
	return l.restate(ref, StateOff, by)
}

// Undo writes the version before the latest as a new version, so an undo is itself undone, refusing a first
// version.
func (l *Layer) Undo(_ context.Context, ref hooks.EntryRef, _ string) (hooks.Version, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	held, found := l.entries[ref]
	if !found || held.connected {
		return hooks.Version{}, hooks.ErrNoEntry
	}
	if len(held.versions) == 1 {
		return hooks.Version{}, hooks.ErrFirstVersion
	}
	latest, prior := held.versions[len(held.versions)-1], held.versions[len(held.versions)-2]
	v := l.record(ref, prior.Body, prior.Provenance)
	held.versions[len(held.versions)-1].UndoOf = latest.Version
	v.UndoOf = latest.Version
	return v, nil
}

// Versions gives every version of an entry, oldest first.
func (l *Layer) Versions(ref hooks.EntryRef) []hooks.Version {
	l.mu.Lock()
	defer l.mu.Unlock()
	if held, found := l.entries[ref]; found {
		return slices.Clone(held.versions)
	}
	return nil
}

// Learned gives the latest version of every learned entry of a set, in one page.
func (l *Layer) Learned(_ context.Context, tenant, set, _ string, _ int) ([]hooks.Version, string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	found := []hooks.Version{}
	for _, ref := range l.order {
		if ref.Tenant == tenant && ref.Set == set && ref.Family == hooks.FamilyKnowledge && !l.entries[ref].connected {
			v, _ := l.latest(ref)
			found = append(found, v)
		}
	}
	return found, "", nil
}

// Entries gives every entry of a set as a rewrite reads it: learned entries live or waiting, and connected ones.
func (l *Layer) Entries(_ context.Context, tenant, set string) ([]rewrite.Entry, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	found := []rewrite.Entry{}
	for _, ref := range l.order {
		v, _ := l.latest(ref)
		if ref.Tenant == tenant && ref.Set == set && v.Provenance.State != StateOff {
			found = append(found, rewrite.Entry{ID: ref.Entry, Text: TextOf(v.Body), Learned: !l.entries[ref].connected})
		}
	}
	return found, nil
}

// SearchWords gives the readable passages of a set whose text holds the words.
func (l *Layer) SearchWords(_ context.Context, s kwire.Search) ([]kwire.Passage, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	found := []kwire.Passage{}
	for _, ref := range l.order {
		v, _ := l.latest(ref)
		readable := l.entries[ref].connected || v.Provenance.State == hooks.StateApproved
		text := TextOf(v.Body)
		if ref.Tenant == s.Tenant && ref.Set == s.Set && readable && strings.Contains(text, s.Words) {
			found = append(found, kwire.Passage{Text: text, Document: ref.Entry})
		}
	}
	return found, nil
}

// SearchMeaning searches by words, as this layer holds no vectors.
func (l *Layer) SearchMeaning(ctx context.Context, s kwire.Search) ([]kwire.Passage, error) {
	return l.SearchWords(ctx, s)
}

// TextOf gives the passages of a document body joined by new lines.
func TextOf(body json.RawMessage) string {
	var doc kwire.Document
	_ = json.Unmarshal(body, &doc)
	texts := []string{}
	for _, p := range doc.Passages {
		texts = append(texts, p.Text)
	}
	return strings.Join(texts, "\n")
}
