// Package hooks is the free learning hooks: one guard-level layer that wraps every memory and knowledge driver, so the
// embedded, Postgres, Data API and driver package stores stay as they are. Every write carries its provenance (a run,
// a person or a learned lesson), a waiting entry is unreadable until a person approves it, every learned or person
// write is a version with one-step undo, and a knowledge set can live in a home on a named connection. This file is
// the seam every workstream builds against: the types, the interfaces, the one readability predicate and the errors.
package hooks

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	memwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// Origin is where an entry came from.
type Origin string

// The three origins of an entry.
const (
	OriginRun     Origin = "run"
	OriginPerson  Origin = "person"
	OriginLearned Origin = "learned"
)

// The two states of an entry: approved is readable, waiting is not until a person approves it.
const (
	StateApproved = "approved"
	StateWaiting  = "waiting"
)

// The two families of entries.
const (
	FamilyMemory    = "memory"
	FamilyKnowledge = "knowledge"
)

// KeepVersions is how many versions each entry keeps; an older one is forgotten when a newer one is recorded.
const KeepVersions = 10

// Provenance is who or what wrote an entry: a run with its agent, a person on the console, or a learned lesson with
// its evidence and the person who approved it.
type Provenance struct {
	Origin       Origin
	State        string
	Run          string
	Agent        string
	AgentVersion string
	WrittenBy    string
	Lesson       string
	ApprovedBy   string
	Evidence     []string
}

// EntryRef names one entry. Family is memory or knowledge; Entry is memory+"|"+subjectKind+"|"+subjectDigest for a
// memory record and the document id for a knowledge document.
type EntryRef struct {
	Tenant string
	Family string
	Set    string
	Entry  string
}

// ID gives the entry's URL-safe id: the base64 of its four parts joined by NUL, without padding.
func (r EntryRef) ID() string {
	return base64.RawURLEncoding.EncodeToString([]byte(strings.Join([]string{r.Tenant, r.Family, r.Set, r.Entry}, "\x00")))
}

// ErrBadRef marks an entry id that is not one ID gave.
var ErrBadRef = errors.New("the entry id is not one the guard gave")

// ParseEntryRef reads an entry id back into its four parts, refusing one that is not base64 of four NUL-joined parts
// of a known family.
func ParseEntryRef(id string) (EntryRef, error) {
	raw, err := base64.RawURLEncoding.DecodeString(id)
	if err != nil {
		return EntryRef{}, fmt.Errorf("%w: %w", ErrBadRef, err)
	}
	parts := strings.Split(string(raw), "\x00")
	if len(parts) != 4 || (parts[1] != FamilyMemory && parts[1] != FamilyKnowledge) {
		return EntryRef{}, ErrBadRef
	}
	return EntryRef{Tenant: parts[0], Family: parts[1], Set: parts[2], Entry: parts[3]}, nil
}

// MemoryEntry gives the Entry part of a memory record's reference.
func MemoryEntry(memory, subjectKind, subjectDigest string) string {
	return memory + "|" + subjectKind + "|" + subjectDigest
}

// Version is one kept version of an entry: its body as it was, its provenance, its subject, and for an undo the
// version it restored.
type Version struct {
	Ref           EntryRef
	Version       int
	Body          json.RawMessage
	Provenance    Provenance
	SubjectKind   string
	SubjectDigest string
	UndoOf        int
	At            time.Time
}

// Readable says whether a memory record with this learning block may be read: one with no block, or an approved one.
// It is the one predicate every memory read path uses.
func Readable(l *memwire.Learning) bool {
	return l == nil || l.State == StateApproved
}

// ReadablePassage says whether a passage may be read: one with no learning block, or an approved one. It is the one
// predicate every knowledge read path uses.
func ReadablePassage(p kwire.Passage) bool {
	return p.Learning == nil || p.Learning.State == StateApproved
}

// Versions keeps the versions of every entry.
type Versions interface {
	// Record keeps a version; a version already kept for the entry is ErrConflict. Only the last KeepVersions stay.
	Record(ctx context.Context, v Version) error
	// List gives the entry's versions newest first, at most limit, KeepVersions when limit is zero or less.
	List(ctx context.Context, ref EntryRef, limit int) ([]Version, error)
	// Get gives one version of an entry, and false when it is not kept.
	Get(ctx context.Context, ref EntryRef, version int) (Version, bool, error)
	// EraseSubject forgets every version of a subject in a tenant and says how many it forgot.
	EraseSubject(ctx context.Context, tenant, subjectKind, subjectDigest string) (int, error)
}

// Layer is the guard-level layer around every memory and knowledge driver.
type Layer interface {
	Get(ctx context.Context, key memwire.Key) (memwire.Record, bool, error)
	Put(ctx context.Context, put memwire.Put, p Provenance) (memwire.PutResult, error)
	StoreLearned(ctx context.Context, tenant string, doc kwire.Document, p Provenance) (int, error)
	SearchWords(ctx context.Context, s kwire.Search) ([]kwire.Passage, error)
	SearchMeaning(ctx context.Context, s kwire.Search) ([]kwire.Passage, error)
	Approve(ctx context.Context, ref EntryRef, approver string) (Version, error)
	SwitchOff(ctx context.Context, ref EntryRef, by string) (Version, error)
	Undo(ctx context.Context, ref EntryRef, by string) (Version, error)
	Learned(ctx context.Context, tenant, set, cursor string, limit int) ([]Version, string, error)
}

// HomeDocument is one learned entry as a document in a knowledge set's home on a named connection, with the subject
// it is about when it names one, so subject:erase finds it there.
type HomeDocument struct {
	Set           string
	Name          string
	Body          string
	ETag          string
	SubjectKind   string
	SubjectDigest string
	Provenance    Provenance
}

// Home is where a knowledge set's learned entries live when it names a connection: store, list and update a document.
type Home interface {
	// Store writes a new document and gives its ETag; a name already there is ErrHomeConflict.
	Store(ctx context.Context, d HomeDocument) (string, error)
	// List gives one page of a set's documents and the cursor of the next, empty on the last.
	List(ctx context.Context, set, cursor string) ([]HomeDocument, string, error)
	// Update replaces a document only while its ETag is still ifMatch, and gives the new ETag; a stale ifMatch is
	// ErrHomeConflict and a missing document is ErrNoEntry.
	Update(ctx context.Context, d HomeDocument, ifMatch string) (string, error)
}

// SubjectPart is one more place a person's data lives, shown and erased by subject:show and subject:erase after the
// records the subjects service holds itself.
type SubjectPart interface {
	Name() string
	Show(ctx context.Context, tenant, subjectKind, subjectDigest string) ([]map[string]any, error)
	Erase(ctx context.Context, tenant, subjectKind, subjectDigest string) (int, error)
}

// The errors of the hooks.
var (
	ErrFirstVersion    = errors.New("the entry is at its first version, so there is nothing to undo")
	ErrNoEntry         = errors.New("no such entry")
	ErrConflict        = errors.New("the entry changed since it was read")
	ErrHomeUnreachable = errors.New("the knowledge set's home cannot be reached, so nothing was answered")
	ErrHomeConflict    = errors.New("the document in the knowledge set's home changed since it was read")
	ErrErased          = errors.New("the entry was erased and is never restored")
)
