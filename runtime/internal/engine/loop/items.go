// Package loop drives the two loop shapes of a plan: for each, where every item is its own result and items may run in
// lanes, and go through, carrying something along, in order and in one lane. Items come a page at a time from a
// bookmark, so the same code goes through ten items or ten million. The package keeps no clock and runs no step: the
// engine gives it the items and the body of one item.
package loop

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Item is one item of a list and the key that names it in its results, its checkpoint and its action id.
type Item struct {
	Key   string
	Value any
}

// Page is one read from a source: its items, the bookmark after them, and whether the source has no more.
type Page struct {
	Items    []Item
	Bookmark string
	Done     bool
}

// Items gives a list a page at a time from a bookmark; an empty bookmark is the start.
type Items interface {
	Next(ctx context.Context, bookmark string) (Page, error)
}

// ErrNotAList marks a loop whose list is not a list.
var ErrNotAList = errors.New("the loop's list is not a list")

// ErrItemKey marks an item that cannot be keyed: the key field is missing or not a string or number.
var ErrItemKey = errors.New("an item has no usable key")

// ErrDuplicateKey marks two items of one list with the same key.
var ErrDuplicateKey = errors.New("two items of the list have the same key")

// List gives a list already in hand a page at a time. Its bookmark is the position of the next item.
type List struct {
	values   []any
	keyField string
	size     int
}

// NewList pages a list held in the context. The value must be a list; keyField names the item field that keys an
// item, and an empty keyField keys each item by its position in the list.
func NewList(value any, keyField string, size int) (*List, error) {
	values, ok := value.([]any)
	if !ok && value != nil {
		return nil, fmt.Errorf("%w: it is %T", ErrNotAList, value)
	}
	return &List{values: values, keyField: keyField, size: max(size, 1)}, nil
}

// Next gives the page that starts at the bookmark.
func (l *List) Next(_ context.Context, bookmark string) (Page, error) {
	from := 0
	if bookmark != "" {
		n, err := strconv.Atoi(bookmark)
		if err != nil || n < 0 || n > len(l.values) {
			return Page{}, fmt.Errorf("the bookmark %q is not a position in the list", bookmark)
		}
		from = n
	}
	to := min(from+l.size, len(l.values))
	page := Page{Bookmark: strconv.Itoa(to), Done: to == len(l.values)}
	for at := from; at < to; at++ {
		key, err := KeyOf(l.values[at], l.keyField, at)
		if err != nil {
			return Page{}, err
		}
		page.Items = append(page.Items, Item{Key: key, Value: l.values[at]})
	}
	return page, nil
}

// Left is how many items the list has from the bookmark on, or below zero for a bookmark that is no position in it.
func (l *List) Left(bookmark string) int {
	from, err := strconv.Atoi(cmp.Or(bookmark, "0"))
	if err != nil {
		return -1
	}
	return len(l.values) - from
}

// KeyOf names an item: the value of its key field, else its position in its source.
func KeyOf(value any, keyField string, position int) (string, error) {
	if keyField == "" {
		return strconv.Itoa(position), nil
	}
	fields, _ := value.(map[string]any)
	switch key := fields[keyField].(type) {
	case string:
		if key != "" {
			return key, nil
		}
	case float64:
		return strconv.FormatFloat(key, 'f', -1, 64), nil
	case int:
		return strconv.Itoa(key), nil
	}
	return "", fmt.Errorf("%w: item %d has no %s that is a string or a number", ErrItemKey, position, keyField)
}

// Segment is an item key as one segment of a step path: <loop>/<segment>.<step>. A slash or a dot in the key is
// escaped, so a key never reaches another item's path or outside the loop.
func Segment(key string) string {
	return strings.ReplaceAll(url.PathEscape(key), ".", "%2E")
}
