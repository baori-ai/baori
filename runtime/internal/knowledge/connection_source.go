package knowledge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/connector/pages"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// SourceCaller calls one read tool of a connection's source by its grant name, <connection>/<tool>.
type SourceCaller interface {
	Call(ctx context.Context, grant string, input map[string]any) (any, error)
}

// Markers keeps the resume marker of each source of a set between syncs.
type Markers interface {
	Marker(ctx context.Context, scope wire.Scope) (string, error)
	KeepMarker(ctx context.Context, scope wire.Scope, marker string) error
}

// HeldMarkers keeps resume markers in memory, for a driver that keeps none.
type HeldMarkers struct {
	mu   sync.Mutex
	held map[wire.Scope]string
}

// Marker gives the kept marker, empty before the first sync.
func (h *HeldMarkers) Marker(_ context.Context, scope wire.Scope) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.held[scope], nil
}

// KeepMarker keeps a marker for the next sync.
func (h *HeldMarkers) KeepMarker(_ context.Context, scope wire.Scope, marker string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.held == nil {
		h.held = map[wire.Scope]string{}
	}
	h.held[scope] = marker
	return nil
}

// Connection is a connection source read through its package's source ability: the changes tool from the kept resume
// marker, page after page, then the read tool, or the export tool for a document kept in the far side's own format,
// for each listed document. The marker is kept only after the sync is applied.
type Connection struct {
	Source  plan.KnowledgeSource
	Ability connections.Source
	Caller  SourceCaller
	Markers Markers
	Now     func() time.Time
}

// Name is the source's place, as its documents are kept under.
func (c Connection) Name() string {
	return c.Source.Location
}

func (c Connection) grant(tool string) string {
	return c.Source.Connection + "/" + tool
}

// Read lists what changed since the kept marker, every page of it: documents read, documents not read with their
// reason, and deletions. A source that lists everything each time gives a whole listing, so a document no longer
// listed is deleted.
func (c Connection) Read(ctx context.Context, set *plan.Step) (Listing, error) {
	var whole Listing
	bookmark := ""
	for page := range pages.MaxPages {
		listing, after, last, err := c.ReadPage(ctx, set, bookmark)
		if page == 0 {
			whole.Incremental = listing.Incremental
		}
		whole.Docs = append(whole.Docs, listing.Docs...)
		whole.NotRead = append(whole.NotRead, listing.NotRead...)
		whole.Refused = append(whole.Refused, listing.Refused...)
		whole.Deleted = append(whole.Deleted, listing.Deleted...)
		if err != nil || last {
			if err == nil && !c.Ability.Changes.Full && after != "" {
				whole.Marker = &MarkerToKeep{
					Markers: c.Markers, Scope: wire.Scope{Tenant: Tenant, Set: set.Set, Source: c.Name()}, Marker: after,
				}
			}
			return whole, err
		}
		bookmark = after
	}
	return whole, nil
}

// reader is the source's changes tool read through the shared bookmarked reader of connector/pages.
func (c Connection) reader() pages.Reader {
	changes := c.Ability.Changes
	input := map[string]any{}
	if changes.Location != "" {
		input[changes.Location] = c.Source.Location
	}
	return pages.Reader{
		Fields: pages.Fields{Bookmark: changes.Marker, Next: changes.Next, Items: changes.Items, Done: changes.Done},
		Input:  input,
		Call: func(ctx context.Context, input map[string]any) (map[string]any, error) {
			answer, err := c.Caller.Call(ctx, c.grant(changes.Tool), input)
			if err != nil {
				return nil, fmt.Errorf("connection %s: %w", c.Source.Connection, err)
			}
			fields, _ := answer.(map[string]any)
			return fields, nil
		},
	}
}

// ReadPage reads one page of what changed: from the kept resume marker at the start, else from the bookmark the page
// before gave. A kept marker the far side no longer knows reads again from the start as a whole listing. The marker is
// not kept here: the sync keeps it through KeepMarker once it is applied.
func (c Connection) ReadPage(ctx context.Context, set *plan.Step, bookmark string) (Listing, string, bool, error) {
	listing := Listing{Incremental: !c.Ability.Changes.Full}
	if refused := classRefusal(set, c.Source, c.Name()); refused != nil {
		listing.Refused = append(listing.Refused, *refused)
		return listing, "", true, nil
	}
	from, err := c.startOf(ctx, set, bookmark)
	if err != nil {
		return listing, "", true, err
	}
	page, err := c.reader().Next(ctx, from)
	if errors.Is(err, connector.ErrGone) && bookmark == "" && from != "" {
		listing.Incremental = false
		page, err = c.reader().Next(ctx, "")
	}
	if err != nil {
		return listing, bookmark, true, err
	}
	for _, item := range page.Items {
		if err := c.take(ctx, set, item, &listing); err != nil {
			return listing, bookmark, true, err
		}
	}
	return listing, page.Bookmark, page.Last, nil
}

// startOf is where a page read starts: the bookmark, else the kept resume marker of a source that lists changes.
func (c Connection) startOf(ctx context.Context, set *plan.Step, bookmark string) (string, error) {
	if bookmark != "" || c.Ability.Changes.Full {
		return bookmark, nil
	}
	kept, err := c.Markers.Marker(ctx, wire.Scope{Tenant: Tenant, Set: set.Set, Source: c.Name()})
	if err != nil {
		return "", fmt.Errorf("the knowledge store could not give the resume marker of %s: %w", c.Name(), err)
	}
	return kept, nil
}

// KeepMarker keeps the marker after the source's last page for the next sync; a source that lists everything each
// time keeps none.
func (c Connection) KeepMarker(ctx context.Context, set *plan.Step, marker string) error {
	if c.Ability.Changes.Full {
		return nil
	}
	keep := &MarkerToKeep{
		Markers: c.Markers, Scope: wire.Scope{Tenant: Tenant, Set: set.Set, Source: c.Name()}, Marker: marker,
	}
	return keep.Keep(ctx)
}

func firstOf(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func (c Connection) take(ctx context.Context, set *plan.Step, item any, listing *Listing) error {
	changes := c.Ability.Changes
	fields, _ := item.(map[string]any)
	id, _ := fields[changes.ID].(string)
	if id == "" {
		return nil
	}
	if deletedIn(fields[changes.Deleted]) {
		listing.Deleted = append(listing.Deleted, id)
		return nil
	}
	name, _ := fields[changes.Name].(string)
	media, _ := fields[changes.Media].(string)
	text, mediaType, err := c.readOne(ctx, id, media)
	if errors.Is(err, connector.ErrNotGiven) {
		listing.NotRead = append(listing.NotRead, Skip{Name: firstOf(name, id), Reason: "the source would not give it"})
		return nil
	}
	if err != nil {
		return err
	}
	body, skip := Readable(firstOf(name, id), mediaType, []byte(text))
	if skip != nil {
		listing.NotRead = append(listing.NotRead, *skip)
		return nil
	}
	doc, refused := c.document(set, id, firstOf(name, id), body)
	if refused != nil {
		listing.Refused = append(listing.Refused, *refused)
		return nil
	}
	listing.Docs = append(listing.Docs, doc)
	return nil
}

func (c Connection) readOne(ctx context.Context, id, media string) (string, string, error) {
	read := c.Ability.Read
	grant, input := c.grant(read.Tool), map[string]any{read.ID: id}
	if read.Location != "" {
		input[read.Location] = c.Source.Location
	}
	if export, ok := ExportOf(media); ok && read.Export != nil {
		grant, input = c.grant(read.Export.Tool), map[string]any{read.Export.ID: id, read.Export.Type: export}
		media = export
	}
	answer, err := c.Caller.Call(ctx, grant, input)
	if err != nil {
		return "", "", fmt.Errorf("connection %s: %w", c.Source.Connection, err)
	}
	fields, _ := answer.(map[string]any)
	body := textIn(fields[firstOf(read.Body, "content")])
	if stated, _ := fields[firstOf(read.Media, "mediaType")].(string); stated != "" {
		media = stated
	}
	return body, firstOf(media, MediaText), nil
}

// deletedIn reads a deletion flag: true, or a deleted facet such as Microsoft Graph's, an object present only on a
// deleted item.
func deletedIn(value any) bool {
	switch flag := value.(type) {
	case bool:
		return flag
	case map[string]any:
		return true
	default:
		return false
	}
}

// textIn gives a read answer's body as text: a string as it is, and a list such as a page's blocks as JSON, for the
// reader of its media type.
func textIn(value any) string {
	switch body := value.(type) {
	case string:
		return body
	case []any:
		data, _ := json.Marshal(body)
		return string(data)
	default:
		return ""
	}
}

func (c Connection) document(set *plan.Step, id, name, text string) (wire.Document, *Skip) {
	class, body := frontMatter(text)
	dataClass, err := ClassOf(Placement{Set: set.DataClass, Source: c.Source.DataClass, Document: class, Name: name})
	if err != nil {
		return wire.Document{}, &Skip{Name: name, Reason: err.Error()}
	}
	title, rest := titled(name, body)
	now := time.Now
	if c.Now != nil {
		now = c.Now
	}
	doc := Doc{
		ID: id, Title: title, Text: rest,
		Source:    wire.PassageSource{Name: c.Source.Connection + "/" + strings.TrimPrefix(c.Name(), "/")},
		DataClass: dataClass, Date: now(),
	}
	return wire.Document{Set: set.Set, Source: c.Name(), Document: id, Version: Version(doc), Passages: Cut(doc)}, nil
}

// MarkerToKeep is the resume marker a sync keeps once it is applied, so a sync stopped before then reads the same
// changes again and nothing is missed.
type MarkerToKeep struct {
	Markers Markers
	Scope   wire.Scope
	Marker  string
}

// Keep keeps the marker for the next sync.
func (m *MarkerToKeep) Keep(ctx context.Context) error {
	if m == nil || m.Markers == nil || m.Marker == "" {
		return nil
	}
	if err := m.Markers.KeepMarker(ctx, m.Scope, m.Marker); err != nil {
		return fmt.Errorf("the knowledge store could not keep the resume marker of %s: %w", m.Scope.Source, err)
	}
	return nil
}

// Matched reads only the documents a search at the source matched, by id, each as a sync reads it: through the read
// tool or its export, left unread or refused with its reason. It never lists the source.
func (c Connection) Matched(ctx context.Context, set *plan.Step, ids []string) (Listing, error) {
	listing := Listing{}
	if refused := classRefusal(set, c.Source, c.Name()); refused != nil {
		listing.Refused = append(listing.Refused, *refused)
		return listing, nil
	}
	for _, id := range ids {
		if err := c.take(ctx, set, map[string]any{c.Ability.Changes.ID: id}, &listing); err != nil {
			return listing, err
		}
	}
	return listing, nil
}
