package homes

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/knowledge/home"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

// driver is the knowledge driver with the homed sets' learned and person documents on their homes.
type driver struct {
	inner kwire.Driver
	homes map[string]home.Searcher
}

func (d driver) Declare() kwire.Declaration { return d.inner.Declare() }

// StoreDocument stores a learned or person document of a homed set as one document of its home, a new one or an
// update of the one there; a synced document, and every document of another set, goes to the run database.
func (d driver) StoreDocument(ctx context.Context, tenant string, doc kwire.Document) (int, int, error) {
	searcher, homed := d.homes[doc.Set]
	if !homed || !learned(doc.Learning) {
		return d.inner.StoreDocument(ctx, tenant, doc)
	}
	kept := homeDocumentOf(doc)
	_, err := searcher.Home.Store(ctx, kept)
	if errors.Is(err, hooks.ErrHomeConflict) {
		err = updated(ctx, searcher.Home, kept)
	}
	if err != nil {
		return 0, 0, err
	}
	return len(doc.Passages), 0, nil
}

func learned(l *kwire.Learning) bool {
	return l != nil && (l.Origin == string(hooks.OriginLearned) || l.Origin == string(hooks.OriginPerson))
}

func homeDocumentOf(doc kwire.Document) hooks.HomeDocument {
	texts := make([]string, 0, len(doc.Passages))
	for _, passage := range doc.Passages {
		texts = append(texts, passage.Text)
	}
	l := doc.Learning
	return hooks.HomeDocument{
		Set: doc.Set, Name: doc.Document, Body: strings.Join(texts, "\n\n"), SubjectKind: doc.SubjectKind,
		SubjectDigest: doc.SubjectDigest,
		Provenance: hooks.Provenance{
			Origin: hooks.Origin(l.Origin), State: l.State, Lesson: l.Lesson, ApprovedBy: l.ApprovedBy,
			Evidence: l.Evidence,
		},
	}
}

// updated replaces the document there under the precondition value it was read at.
func updated(ctx context.Context, h *home.Home, d hooks.HomeDocument) error {
	cursor := ""
	for {
		page, next, err := h.List(ctx, d.Set, cursor)
		if err != nil {
			return err
		}
		for _, there := range page {
			if there.Name == d.Name {
				_, err := h.Update(ctx, d, there.ETag)
				return err
			}
		}
		if next == "" {
			return fmt.Errorf("%w: %s", hooks.ErrNoEntry, d.Name)
		}
		cursor = next
	}
}

func (d driver) DeleteDocument(ctx context.Context, scope kwire.Scope, document string) (int, error) {
	return d.inner.DeleteDocument(ctx, scope, document)
}

func (d driver) DeleteSubject(ctx context.Context, tenant, kind, digest string) (int, error) {
	return d.inner.DeleteSubject(ctx, tenant, kind, digest)
}

// SearchWords answers a homed set from the run database and its home together; a home that cannot be read fails
// the whole search with no passage.
func (d driver) SearchWords(ctx context.Context, s kwire.Search) ([]kwire.Passage, error) {
	found, err := d.inner.SearchWords(ctx, s)
	if err != nil {
		return nil, err
	}
	return d.withHome(ctx, s, found)
}

// SearchMeaning answers a homed set's home by its words, as a home keeps no vectors.
func (d driver) SearchMeaning(ctx context.Context, s kwire.Search) ([]kwire.Passage, error) {
	found, err := d.inner.SearchMeaning(ctx, s)
	if err != nil {
		return nil, err
	}
	return d.withHome(ctx, s, found)
}

func (d driver) withHome(ctx context.Context, s kwire.Search, found []kwire.Passage) ([]kwire.Passage, error) {
	searcher, homed := d.homes[s.Set]
	if !homed {
		return found, nil
	}
	held, err := searcher.Search(ctx, s)
	if err != nil {
		return nil, err
	}
	found = append(found, held...)
	if s.Limit > 0 && len(found) > s.Limit {
		found = found[:s.Limit]
	}
	return found, nil
}

func (d driver) ListDocuments(ctx context.Context, scope kwire.Scope) ([]kwire.DocumentRef, error) {
	return d.inner.ListDocuments(ctx, scope)
}

func (d driver) Count(ctx context.Context, scope kwire.Scope) (kwire.Counted, error) {
	return d.inner.Count(ctx, scope)
}

type reReading struct {
	driver
	hooks.ReReads
}
