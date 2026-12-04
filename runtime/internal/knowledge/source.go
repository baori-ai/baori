package knowledge

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// MaxDocumentBytes is the size past which a document is listed as not read rather than cut.
const MaxDocumentBytes = 1 << 20

// Skip is one document or source a sync did not take, with the reason in one sentence and never its text.
type Skip struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// Listing is what one source gave a sync: the documents it read, those it listed and could not read, and those it
// refused, such as a document looser than its set or a file outside the folder.
type Listing struct {
	Docs    []wire.Document
	NotRead []Skip
	Refused []Skip
	// Incremental marks a listing of what changed since the last sync: a document it does not list is unchanged, and
	// only those in Deleted are removed.
	Incremental bool
	Deleted     []string
	// Marker is the resume marker kept once the sync is applied.
	Marker *MarkerToKeep
}

// Reader is one source of a set as a sync reads it.
type Reader interface {
	Name() string
	Read(ctx context.Context, set *plan.Step) (Listing, error)
}

// Folder is a folder source read through a filesystem seam: only files inside its location, never through a link.
type Folder struct {
	FS     fs.FS
	Source plan.KnowledgeSource
}

// Name is the folder's location.
func (f Folder) Name() string {
	return f.Source.Location
}

// Read lists the folder's files: Markdown and text cut into passages, any other file listed as not read, a file over
// the size limit listed as not read, and a link or a path that leaves the folder refused.
func (f Folder) Read(_ context.Context, set *plan.Step) (Listing, error) {
	var listing Listing
	location := f.Source.Location
	if refused := f.refusal(set); refused != nil {
		listing.Refused = append(listing.Refused, *refused)
		return listing, nil
	}
	err := fs.WalkDir(f.FS, location, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("the knowledge folder %s cannot be read: %w", location, err)
		}
		if entry.IsDir() {
			return nil
		}
		f.take(set, name, entry, &listing)
		return nil
	})
	return listing, err
}

// refusal is the skip of a folder that leaves the app or is looser than its set, or nil.
func (f Folder) refusal(set *plan.Step) *Skip {
	location := f.Source.Location
	if location != path.Clean(location) || strings.HasPrefix(location, "..") || path.IsAbs(location) ||
		!fs.ValidPath(location) {
		return &Skip{Name: location, Reason: "the folder leaves the app"}
	}
	return classRefusal(set, f.Source, location)
}

func (f Folder) take(set *plan.Step, name string, entry fs.DirEntry, listing *Listing) {
	switch info, err := entry.Info(); {
	case entry.Type()&fs.ModeSymlink != 0:
		listing.Refused = append(listing.Refused, Skip{Name: name, Reason: "a link is never followed out of the folder"})
	case !readable(name):
		listing.NotRead = append(listing.NotRead, Skip{Name: name, Reason: "not a type sync reads"})
	case err != nil || info.Size() > MaxDocumentBytes:
		listing.NotRead = append(listing.NotRead, Skip{Name: name, Reason: "over the size limit or unreadable"})
	default:
		doc, err := documentOf(f.FS, set, f.Source, name)
		if errors.Is(err, errNotUTF8) {
			listing.NotRead = append(listing.NotRead, Skip{Name: name, Reason: err.Error()})
			return
		}
		if err != nil {
			listing.Refused = append(listing.Refused, Skip{Name: name, Reason: err.Error()})
			return
		}
		listing.Docs = append(listing.Docs, doc)
	}
}

// classRefusal is the skip of a source looser than its set, or nil.
func classRefusal(set *plan.Step, source plan.KnowledgeSource, name string) *Skip {
	if _, err := ClassOf(Placement{Set: set.DataClass, Source: source.DataClass, Name: name}); err != nil {
		return &Skip{Name: name, Reason: err.Error()}
	}
	return nil
}
