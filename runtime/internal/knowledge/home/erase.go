package home

import (
	"context"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/hooks"
)

// Subject gives every document of the set about one subject. A home has no delete tool in either package's
// documentHome, so EraseSubject overwrites each such document, under its precondition value, with an envelope that
// keeps no data and no subject; the home skips it on every read after. A document names no subject unless its writer
// named one, so an empty kind or digest finds none.
func (h *Home) Subject(ctx context.Context, set, kind, digest string) ([]hooks.HomeDocument, error) {
	if kind == "" || digest == "" {
		return nil, nil
	}
	var about []hooks.HomeDocument
	cursor := ""
	for range maxPages {
		page, next, err := h.List(ctx, set, cursor)
		if err != nil {
			return nil, err
		}
		for _, doc := range page {
			if doc.SubjectKind == kind && doc.SubjectDigest == digest {
				about = append(about, doc)
			}
		}
		if next == "" {
			return about, nil
		}
		cursor = next
	}
	return nil, fmt.Errorf("%w: the home of %s lists more pages than a subject read reads", hooks.ErrHomeUnreachable, set)
}

// EraseSubject empties every document of the set about one subject and says how many it emptied.
func (h *Home) EraseSubject(ctx context.Context, set, kind, digest string) (int, error) {
	about, err := h.Subject(ctx, set, kind, digest)
	if err != nil {
		return 0, err
	}
	for n, doc := range about {
		if _, err := h.replace(ctx, doc, doc.ETag, erasedText()); err != nil {
			return n, err
		}
	}
	return len(about), nil
}
