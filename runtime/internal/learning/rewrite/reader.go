package rewrite

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/hooks"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

// LearnedPage is how many learned entries the reader asks the layer for at once.
const LearnedPage = 100

// SetReader reads a knowledge set through the hooks layer, which gives its learned entries with their bodies, and
// the knowledge driver, which lists every document; a listed document that is not learned is a connected one.
type SetReader struct {
	Layer     hooks.Layer
	Documents kwire.Driver
}

var _ Reader = SetReader{}

// Entries gives every learned entry with its text, then every connected document by its id.
func (r SetReader) Entries(ctx context.Context, tenant, set string) ([]Entry, error) {
	entries, err := r.learned(ctx, tenant, set)
	if err != nil {
		return nil, err
	}
	learned := map[string]bool{}
	for _, e := range entries {
		learned[e.ID] = true
	}
	refs, err := r.Documents.ListDocuments(ctx, kwire.Scope{Tenant: tenant, Set: set})
	if err != nil {
		return nil, fmt.Errorf("listing the documents of %s: %w", set, err)
	}
	for _, ref := range refs {
		if !learned[ref.Document] {
			entries = append(entries, Entry{ID: ref.Document})
			learned[ref.Document] = true
		}
	}
	return entries, nil
}

func (r SetReader) learned(ctx context.Context, tenant, set string) ([]Entry, error) {
	entries := []Entry{}
	cursor := ""
	for {
		page, next, err := r.Layer.Learned(ctx, tenant, set, cursor, LearnedPage)
		if err != nil {
			return nil, fmt.Errorf("reading the learned entries of %s: %w", set, err)
		}
		for _, v := range page {
			entries = append(entries, Entry{ID: v.Ref.Entry, Text: textOf(v.Body), Learned: true})
		}
		if next == "" || next == cursor {
			return entries, nil
		}
		cursor = next
	}
}

func textOf(body json.RawMessage) string {
	var doc kwire.Document
	if json.Unmarshal(body, &doc) != nil {
		return string(body)
	}
	texts := make([]string, 0, len(doc.Passages))
	for _, p := range doc.Passages {
		texts = append(texts, p.Text)
	}
	return strings.Join(texts, "\n")
}
