package knowledge

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// ConnectionSource is a set's first connection source, which its Knowledge.fake documents stand in for.
func ConnectionSource(set *plan.Step) (plan.KnowledgeSource, bool) {
	for _, source := range set.Sources {
		if source.Kind == plan.SourceConnection {
			return source, true
		}
	}
	return plan.KnowledgeSource{}, false
}

// ReadFakes reads the sample documents a Knowledge.fake gives a set, by document id as text with headings, into the
// driver in place of its connection source, so a fakes run searches them like any document. Each passage names the
// connection and the place in it as its source.
func ReadFakes(ctx context.Context, driver wire.Driver, set *plan.Step, documents map[string]string, now time.Time) (
	Synced, error,
) {
	var synced Synced
	source, ok := ConnectionSource(set)
	if !ok {
		return synced, nil
	}
	docs := make([]wire.Document, 0, len(documents))
	for _, id := range slices.Sorted(maps.Keys(documents)) {
		class, body := frontMatter(documents[id])
		dataClass, err := ClassOf(Placement{Set: set.DataClass, Source: source.DataClass, Document: class, Name: id})
		if err != nil {
			return synced, err
		}
		title, text := titled(id, body)
		doc := Doc{
			ID: id, Title: title, Text: text, Source: wire.PassageSource{Name: source.Connection + "/" + source.Location},
			DataClass: dataClass, Date: now,
		}
		docs = append(docs, wire.Document{
			Set: set.Set, Source: source.Location, Document: id, Version: Version(doc), Passages: Cut(doc),
		})
	}
	err := store(ctx, driver, docs, &synced)
	return synced, err
}
