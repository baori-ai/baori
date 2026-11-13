// Package fake is the knowledge driver of fakes mode: documents kept for one dev session and found by words, with no
// key and no model. It is not durable and cannot search by meaning.
package fake

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

// Name is the driver name the fake declares, and the store knowledge events name.
const Name = "fake"

// ErrNoMeaning answers a search by meaning, which the fake cannot run.
var ErrNoMeaning = errors.New("the fake knowledge driver searches by words only")

// held is one stored document and the tenant it belongs to.
type held struct {
	tenant   string
	document wire.Document
}

// Driver is the session-lived knowledge driver.
type Driver struct {
	mu        sync.Mutex
	documents []held
}

// New gives an empty driver.
func New() *Driver {
	return &Driver{}
}

// Declare says the fake speaks knowledge: 1, searches by words and keeps nothing past the session.
func (d *Driver) Declare() wire.Declaration {
	return wire.Declaration{Knowledge: wire.Version, Driver: Name, Abilities: wire.Abilities{Words: true}}
}

// StoreDocument keeps a document, replacing every passage of an older version of it.
func (d *Driver) StoreDocument(_ context.Context, tenant string, document wire.Document) (int, int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	replaced := 0
	d.documents = slices.DeleteFunc(d.documents, func(each held) bool {
		same := each.tenant == tenant && each.document.Set == document.Set &&
			each.document.Source == document.Source && each.document.Document == document.Document
		if same {
			replaced += len(each.document.Passages)
		}
		return same
	})
	d.documents = append(d.documents, held{tenant: tenant, document: document})
	return len(document.Passages), replaced, nil
}

// DeleteDocument removes one document of a scope and says how many passages went with it.
func (d *Driver) DeleteDocument(_ context.Context, scope wire.Scope, document string) (int, error) {
	return d.remove(func(each held) bool { return within(each, scope) && each.document.Document == document }), nil
}

// DeleteSubject removes every document about a subject in its tenant.
func (d *Driver) DeleteSubject(_ context.Context, tenant, subjectKind, subjectDigest string) (int, error) {
	return d.remove(func(each held) bool {
		return each.tenant == tenant && each.document.SubjectKind == subjectKind &&
			each.document.SubjectDigest == subjectDigest
	}), nil
}

func (d *Driver) remove(gone func(held) bool) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	removed := 0
	d.documents = slices.DeleteFunc(d.documents, func(each held) bool {
		if gone(each) {
			removed += len(each.document.Passages)
			return true
		}
		return false
	})
	return removed
}

// SearchWords gives the passages of a set that share a word with the question, each scored by the share of the
// question's words it holds; the guard ranks them again.
func (d *Driver) SearchWords(_ context.Context, search wire.Search) ([]wire.Passage, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	asked := strings.Fields(strings.ToLower(search.Words))
	var found []wire.Passage
	for _, each := range d.documents {
		if !within(each, wire.Scope{Tenant: search.Tenant, Set: search.Set}) || !subjectFits(each, search) {
			continue
		}
		for _, passage := range each.document.Passages {
			if shared := shares(strings.ToLower(passage.Address+" "+passage.Text), asked); shared > 0 {
				score := float64(shared) / float64(len(asked))
				passage.Score = &score
				found = append(found, passage)
			}
		}
	}
	if search.Limit > 0 && len(found) > search.Limit {
		found = found[:search.Limit]
	}
	return found, nil
}

// SearchMeaning is not an ability of the fake.
func (d *Driver) SearchMeaning(context.Context, wire.Search) ([]wire.Passage, error) {
	return nil, ErrNoMeaning
}

// ListDocuments gives the documents of a scope.
func (d *Driver) ListDocuments(_ context.Context, scope wire.Scope) ([]wire.DocumentRef, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var refs []wire.DocumentRef
	for _, each := range d.documents {
		if within(each, scope) {
			doc := each.document
			refs = append(refs, wire.DocumentRef{
				Set: doc.Set, Source: doc.Source, Document: doc.Document, Version: doc.Version, Passages: len(doc.Passages),
			})
		}
	}
	return refs, nil
}

// Count says how many documents and passages a scope holds.
func (d *Driver) Count(ctx context.Context, scope wire.Scope) (wire.Counted, error) {
	refs, _ := d.ListDocuments(ctx, scope)
	counted := wire.Counted{Documents: len(refs)}
	for _, ref := range refs {
		counted.Passages += ref.Passages
	}
	return counted, nil
}

func within(each held, scope wire.Scope) bool {
	return each.tenant == scope.Tenant && (scope.Set == "" || each.document.Set == scope.Set) &&
		(scope.Source == "" || each.document.Source == scope.Source)
}

func subjectFits(each held, search wire.Search) bool {
	return search.SubjectDigest == "" || (each.document.SubjectKind == search.SubjectKind &&
		each.document.SubjectDigest == search.SubjectDigest)
}

// shares counts the asked words a text holds; the share of them is the score the fake gives.
func shares(text string, asked []string) int {
	shared := 0
	for _, word := range asked {
		if strings.Contains(text, strings.Trim(word, "?.,!")) {
			shared++
		}
	}
	return shared
}
