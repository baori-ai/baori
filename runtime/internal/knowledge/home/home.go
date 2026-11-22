// Package home keeps a knowledge set's learned entries as documents on a named connection, one document per entry, in
// the folder the set names and nowhere else. It implements hooks.Home over the tools the connector declares as its
// documentHome (store, list, update) and the one read tool of the package, called through the guard's connector
// caller, so the guard's grants, hosts and fakes apply to every call. An update first reads the document's current
// precondition value (an S3 ETag, a Drive file version) under the set's write lock and refuses a stale one with
// hooks.ErrHomeConflict, never retrying. Search reads the whole home and answers every approved passage or fails with
// hooks.ErrHomeUnreachable and no passage at all; a waiting passage is filtered out of every read.
package home

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/hooks"
)

// Caller calls one tool of a connection by its grant name, <connection>/<tool>.
type Caller interface {
	Call(ctx context.Context, grant string, input map[string]any) (any, error)
}

// Tools names the tools of the connector package a home calls: the three of its documentHome and the one that reads a
// document by its address.
type Tools struct {
	Store, List, Update, Read string
}

// Config is one knowledge set's home: the connection, its tools, the shape its tools take, the folder of each set and
// the log a document the guard did not write is named on (the default log when nil).
type Config struct {
	Connection string
	Tools      Tools
	Shape      Shape
	Folders    map[string]string
	Caller     Caller
	Log        *slog.Logger
}

// Home is a knowledge set's home on a named connection.
type Home struct {
	config Config
	mu     sync.Mutex
}

var _ hooks.Home = (*Home)(nil)

// New gives the home of the sets the config names a folder for.
func New(config Config) *Home {
	return &Home{config: config}
}

func (h *Home) log() *slog.Logger {
	if h.config.Log == nil {
		return slog.Default()
	}
	return h.config.Log
}

func (h *Home) grant(tool string) string {
	return h.config.Connection + "/" + tool
}

func (h *Home) call(ctx context.Context, tool string, input map[string]any) (any, error) {
	answer, err := h.config.Caller.Call(ctx, h.grant(tool), input)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", hooks.ErrHomeUnreachable, h.grant(tool), err)
	}
	return answer, nil
}

func (h *Home) folder(set string) (string, error) {
	folder, ok := h.config.Folders[set]
	if !ok || folder == "" {
		return "", fmt.Errorf("the knowledge set %s names no folder on the connection %s", set, h.config.Connection)
	}
	return folder, nil
}

func (h *Home) entries(ctx context.Context, folder, cursor string) ([]Entry, string, error) {
	answer, err := h.call(ctx, h.config.Tools.List, h.config.Shape.ListInput(folder, cursor))
	if err != nil {
		return nil, "", err
	}
	found, next, err := h.config.Shape.Entries(answer, folder)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %s: %w", hooks.ErrHomeUnreachable, h.grant(h.config.Tools.List), err)
	}
	return found, next, nil
}

func (h *Home) find(ctx context.Context, folder, name string) (Entry, bool, error) {
	cursor := ""
	for range maxPages {
		found, next, err := h.entries(ctx, folder, cursor)
		if err != nil {
			return Entry{}, false, err
		}
		for _, entry := range found {
			if entry.Name == name {
				return entry, true, nil
			}
		}
		if next == "" {
			return Entry{}, false, nil
		}
		cursor = next
	}
	return Entry{}, false, nil
}

const maxPages = 1000

// Store writes a new document into the set's folder and gives its precondition value. A name already there is
// hooks.ErrHomeConflict.
func (h *Home) Store(ctx context.Context, d hooks.HomeDocument) (string, error) {
	folder, err := h.folder(d.Set)
	if err != nil {
		return "", err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, there, err := h.find(ctx, folder, d.Name); err != nil {
		return "", err
	} else if there {
		return "", fmt.Errorf("%w: %s is there already", hooks.ErrHomeConflict, d.Name)
	}
	answer, err := h.call(ctx, h.config.Tools.Store, h.config.Shape.StoreInput(folder, d.Name, encode(d)))
	if err != nil {
		return "", err
	}
	return h.config.Shape.Stored(answer), nil
}

// Update replaces a document only while its precondition value is still ifMatch. A stale one is
// hooks.ErrHomeConflict, a missing document is hooks.ErrNoEntry, and nothing is retried.
func (h *Home) Update(ctx context.Context, d hooks.HomeDocument, ifMatch string) (string, error) {
	return h.replace(ctx, d, ifMatch, encode(d))
}

func (h *Home) replace(ctx context.Context, d hooks.HomeDocument, ifMatch, text string) (string, error) {
	folder, err := h.folder(d.Set)
	if err != nil {
		return "", err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	entry, there, err := h.find(ctx, folder, d.Name)
	if err != nil {
		return "", err
	}
	if !there {
		return "", fmt.Errorf("%w: %s", hooks.ErrNoEntry, d.Name)
	}
	if entry.ETag != ifMatch {
		return "", fmt.Errorf("%w: %s is at %q, not %q", hooks.ErrHomeConflict, d.Name, entry.ETag, ifMatch)
	}
	answer, err := h.call(ctx, h.config.Tools.Update, h.config.Shape.UpdateInput(entry, text))
	if err != nil {
		return "", err
	}
	return h.config.Shape.Stored(answer), nil
}

// List gives one page of a set's documents, each read in full, and the cursor of the next page. A document in the
// folder the guard did not write (a README a person dropped there) is skipped and logged, so it never fails a search;
// a document subject:erase emptied is skipped too.
func (h *Home) List(ctx context.Context, set, cursor string) ([]hooks.HomeDocument, string, error) {
	folder, err := h.folder(set)
	if err != nil {
		return nil, "", err
	}
	found, next, err := h.entries(ctx, folder, cursor)
	if err != nil {
		return nil, "", err
	}
	docs := make([]hooks.HomeDocument, 0, len(found))
	for _, entry := range found {
		answer, err := h.call(ctx, h.config.Tools.Read, h.config.Shape.ReadInput(entry))
		if err != nil {
			return nil, "", err
		}
		doc, erased, err := decode(set, entry, h.config.Shape.Body(answer))
		if err != nil {
			h.log().Warn("knowledge home: skipped a document the guard did not write",
				"connection", h.config.Connection, "set", set, "document", entry.Name, "error", err)
		}
		if err == nil && !erased {
			docs = append(docs, doc)
		}
	}
	return docs, next, nil
}

var errShape = errors.New("the connector answered in a shape the home does not read")
