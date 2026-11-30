package knowledgestep

import (
	"context"
	"io/fs"

	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// notReadIn counts the files of a set's folder sources a read-in does not take, listed as a sync lists them: Word,
// PDF and any other file that is not Markdown or text, never skipped without a count.
func notReadIn(ctx context.Context, fsys fs.FS, set *plan.Step) int {
	count := 0
	for _, source := range set.Sources {
		if source.Kind != plan.SourceFolder {
			continue
		}
		listing, err := knowledge.Folder{FS: fsys, Source: source}.Read(ctx, set)
		if err == nil {
			count += len(listing.NotRead)
		}
	}
	return count
}
