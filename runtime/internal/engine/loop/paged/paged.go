// Package paged gives a loop its items from a connector read tool, page by page through the one bookmarked reader of
// section 7, B11, so a loop over a connector goes through ten records or ten million with the same code and the
// developer never sees a page. Each item is keyed by the far side's own record id, never by its place in a page.
package paged

import (
	"context"
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/connector/pages"
	"github.com/baori-ai/baori/runtime/internal/engine/loop"
)

// ErrNoID marks a paged read tool that names no id field, so its items could only be keyed by position.
var ErrNoID = errors.New("the paged read tool names no id field to key its items by")

// Source is a loop's items read from a connector read tool page by page.
type Source struct {
	reader pages.Reader
	id     string
	given  map[string]bool
	// Restarted is told the bookmark the far side refused, when the read goes back to the start; it may be nil.
	Restarted func(refused string)
}

// New reads a loop's items through the reader, keying each by the id field: the loop's keyedBy, else the pages
// block's id. No id field is refused, as a key by position in a page would change when the far side's list moves.
func New(reader pages.Reader, id string) (*Source, error) {
	if id == "" {
		return nil, ErrNoID
	}
	return &Source{reader: reader, id: id, given: map[string]bool{}}, nil
}

// Given marks keys already handled, such as the results a checkpoint kept, so a read that starts again from the
// beginning does not hand them out twice.
func (s *Source) Given(keys ...string) {
	for _, key := range keys {
		s.given[key] = true
	}
}

// Next gives the page after the bookmark with each item keyed, and the bookmark after it. When the far side no longer
// knows the bookmark (it expired), the read goes back to the start, Restarted is told, and the items already handed
// out are left out, so no item is handled twice.
func (s *Source) Next(ctx context.Context, bookmark string) (loop.Page, error) {
	read, err := s.reader.Next(ctx, bookmark)
	if errors.Is(err, connector.ErrGone) && bookmark != "" {
		if s.Restarted != nil {
			s.Restarted(bookmark)
		}
		bookmark = ""
		read, err = s.reader.Next(ctx, bookmark)
	}
	for range pages.MaxPages {
		if err != nil {
			return loop.Page{}, fmt.Errorf("reading the page after %q: %w", bookmark, err)
		}
		page, keyErr := s.keyed(read)
		if keyErr != nil || len(page.Items) > 0 || page.Done {
			return page, keyErr
		}
		bookmark = read.Bookmark
		read, err = s.reader.Next(ctx, bookmark)
	}
	return loop.Page{}, fmt.Errorf("reading the page after %q: %d pages held nothing new", bookmark, pages.MaxPages)
}

// keyed keys the items of a page read, leaving out those already handed out.
func (s *Source) keyed(read pages.Page) (loop.Page, error) {
	page := loop.Page{Bookmark: read.Bookmark, Done: read.Last, Items: make([]loop.Item, 0, len(read.Items))}
	for at, value := range read.Items {
		key, err := loop.KeyOf(value, s.id, at)
		if err != nil {
			return loop.Page{}, err
		}
		if s.given[key] {
			continue
		}
		s.given[key] = true
		page.Items = append(page.Items, loop.Item{Key: key, Value: value})
	}
	return page, nil
}
