// Package pages is the one bookmarked reader of section 7, B11: a connector read tool is read page by page, each page
// giving its items and the bookmark after it, so a reader stopped mid-way goes on from the bookmark with no item lost
// or read twice. Every consumer reads through it (knowledge syncs and loops over a connector); none copies the page
// loop, and the developer never sees a page or a bookmark.
package pages

import (
	"context"
	"net/url"
	"strings"
)

// MaxPages bounds the pages one read goes through.
const MaxPages = 1000

// Fields name the parts of a paged read tool: the input field the bookmark is sent in, the answer fields of the next
// bookmark, the items and an optional done bookmark, and an optional input field the page size is sent in.
type Fields struct {
	Bookmark string
	Next     string
	Items    string
	Done     string
	Size     string
}

// Call calls the read tool with an input and gives its answer's fields.
type Call func(ctx context.Context, input map[string]any) (map[string]any, error)

// Page is one page read: its items, the bookmark after it, and whether it was the last.
type Page struct {
	Items    []any
	Bookmark string
	Last     bool
}

// Reader reads one read tool page by page. Input is sent with every page; PageSize, when set with a Size field, too.
type Reader struct {
	Fields   Fields
	Call     Call
	Input    map[string]any
	PageSize int
}

// Next reads the page after the bookmark, the first page from an empty one.
func (r Reader) Next(ctx context.Context, bookmark string) (Page, error) {
	input := make(map[string]any, len(r.Input)+2)
	for name, value := range r.Input {
		input[name] = value
	}
	if bookmark != "" {
		input[r.Fields.Bookmark] = bookmark
	}
	if r.Fields.Size != "" && r.PageSize > 0 {
		input[r.Fields.Size] = r.PageSize
	}
	fields, err := r.Call(ctx, input)
	if err != nil {
		return Page{Bookmark: bookmark, Last: true}, err
	}
	items, _ := fields[r.Fields.Items].([]any)
	after, last := Turn(r.Fields, fields, bookmark, len(items))
	return Page{Items: items, Bookmark: after, Last: last}, nil
}

// All reads every page from the bookmark, at most MaxPages, handing each page's items to take, and gives the bookmark
// after the last page read. A failed page gives the bookmark the read started from, so it is read again from there.
func (r Reader) All(ctx context.Context, from string, take func(items []any) error) (string, error) {
	bookmark := from
	for range MaxPages {
		page, err := r.Next(ctx, bookmark)
		if err == nil {
			err = take(page.Items)
		}
		if err != nil {
			return from, err
		}
		bookmark = page.Bookmark
		if page.Last {
			break
		}
	}
	return bookmark, nil
}

// Turn gives the bookmark after a page and whether it was the last: the done bookmark when the answer gives one, else
// the next one, the last page being one that lists nothing or gives no new bookmark.
func Turn(fields Fields, answer map[string]any, bookmark string, listed int) (string, bool) {
	if done := MarkerIn(answer[fields.Done]); fields.Done != "" && done != "" {
		return done, true
	}
	next := MarkerIn(answer[fields.Next])
	if next == "" || next == bookmark || listed == 0 {
		if next == "" {
			next = bookmark
		}
		return next, true
	}
	return next, false
}

// MarkerIn reads a bookmark, or the token of a link that carries one as a parameter or as delta(token=...).
func MarkerIn(value any) string {
	text, _ := value.(string)
	if link, err := url.Parse(text); err == nil && link.Scheme == "https" {
		for _, name := range []string{"token", "pageToken", "$skiptoken", "$deltatoken"} {
			if token := link.Query().Get(name); token != "" {
				return token
			}
		}
		if _, call, found := strings.Cut(link.Path, "(token="); found {
			return strings.Trim(strings.TrimSuffix(call, ")"), "'")
		}
	}
	return text
}
