// Package hookstest holds the in-memory Versions and Home of the learning hooks, and the one conformance suite every
// Versions and Home passes: these fakes, the run database's entry versions and a home on a named connection alike.
package hookstest

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/hooks"
)

// Versions is the entry versions held in this process.
type Versions struct {
	mu   sync.Mutex
	kept map[hooks.EntryRef][]hooks.Version
}

// NewVersions gives empty versions.
func NewVersions() *Versions {
	return &Versions{kept: map[hooks.EntryRef][]hooks.Version{}}
}

var _ hooks.Versions = (*Versions)(nil)

// Record keeps a version, refusing one already kept, and forgets the oldest past KeepVersions.
func (v *Versions) Record(_ context.Context, version hooks.Version) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	held := v.kept[version.Ref]
	if slices.ContainsFunc(held, func(k hooks.Version) bool { return k.Version == version.Version }) {
		return fmt.Errorf("%w: version %d of the entry is kept already", hooks.ErrConflict, version.Version)
	}
	held = append(held, version)
	slices.SortFunc(held, func(a, b hooks.Version) int { return b.Version - a.Version })
	v.kept[version.Ref] = held[:min(len(held), hooks.KeepVersions)]
	return nil
}

// List gives the entry's versions newest first.
func (v *Versions) List(_ context.Context, ref hooks.EntryRef, limit int) ([]hooks.Version, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if limit <= 0 {
		limit = hooks.KeepVersions
	}
	held := v.kept[ref]
	return slices.Clone(held[:min(len(held), limit)]), nil
}

// Get gives one kept version.
func (v *Versions) Get(_ context.Context, ref hooks.EntryRef, version int) (hooks.Version, bool, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	for _, k := range v.kept[ref] {
		if k.Version == version {
			return k, true, nil
		}
	}
	return hooks.Version{}, false, nil
}

// EraseSubject forgets every version of a subject in a tenant.
func (v *Versions) EraseSubject(_ context.Context, tenant, subjectKind, subjectDigest string) (int, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	erased := 0
	for ref, held := range v.kept {
		if ref.Tenant != tenant {
			continue
		}
		left := slices.DeleteFunc(held, func(k hooks.Version) bool {
			return k.SubjectKind == subjectKind && k.SubjectDigest == subjectDigest
		})
		erased += len(held) - len(left)
		v.kept[ref] = left
	}
	return erased, nil
}

// HomePage is how many documents one page of the in-memory home holds.
const HomePage = 2

// Home is a knowledge set's home held in this process. Unreachable makes every call fail with ErrHomeUnreachable.
type Home struct {
	mu          sync.Mutex
	docs        []hooks.HomeDocument
	tag         int
	Unreachable bool
}

// NewHome gives an empty home.
func NewHome() *Home {
	return &Home{}
}

var _ hooks.Home = (*Home)(nil)

func (h *Home) find(set, name string) int {
	return slices.IndexFunc(h.docs, func(d hooks.HomeDocument) bool { return d.Set == set && d.Name == name })
}

func (h *Home) nextTag() string {
	h.tag++
	return "etag-" + strconv.Itoa(h.tag)
}

// Store writes a new document.
func (h *Home) Store(_ context.Context, d hooks.HomeDocument) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.Unreachable {
		return "", hooks.ErrHomeUnreachable
	}
	if h.find(d.Set, d.Name) >= 0 {
		return "", fmt.Errorf("%w: %s is there already", hooks.ErrHomeConflict, d.Name)
	}
	d.ETag = h.nextTag()
	h.docs = append(h.docs, d)
	return d.ETag, nil
}

// List gives one page of a set's documents, the cursor being how many came before.
func (h *Home) List(_ context.Context, set, cursor string) ([]hooks.HomeDocument, string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.Unreachable {
		return nil, "", hooks.ErrHomeUnreachable
	}
	from := 0
	if cursor != "" {
		parsed, err := strconv.Atoi(cursor)
		if err != nil || parsed < 0 {
			return nil, "", fmt.Errorf("the cursor %q is not one the home gave", cursor)
		}
		from = parsed
	}
	inSet := slices.DeleteFunc(slices.Clone(h.docs), func(d hooks.HomeDocument) bool { return d.Set != set })
	if from >= len(inSet) {
		return []hooks.HomeDocument{}, "", nil
	}
	to := min(len(inSet), from+HomePage)
	next := ""
	if to < len(inSet) {
		next = strconv.Itoa(to)
	}
	return inSet[from:to], next, nil
}

// Update replaces a document while its ETag is still ifMatch.
func (h *Home) Update(_ context.Context, d hooks.HomeDocument, ifMatch string) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.Unreachable {
		return "", hooks.ErrHomeUnreachable
	}
	at := h.find(d.Set, d.Name)
	if at < 0 {
		return "", fmt.Errorf("%w: %s", hooks.ErrNoEntry, d.Name)
	}
	if h.docs[at].ETag != ifMatch {
		return "", fmt.Errorf("%w: %s", hooks.ErrHomeConflict, d.Name)
	}
	d.ETag = h.nextTag()
	h.docs[at] = d
	return d.ETag, nil
}
