package knowledge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// maxPages bounds the pages one sync reads from one source.
const maxPages = 1000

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

// Read lists what changed since the kept marker: documents read, documents not read with their reason, and
// deletions. A source that lists everything each time gives a whole listing, so a document no longer listed is deleted.
func (c Connection) Read(ctx context.Context, set *plan.Step) (Listing, error) {
	listing := Listing{Incremental: !c.Ability.Changes.Full}
	if refused := classRefusal(set, c.Source, c.Name()); refused != nil {
		listing.Refused = append(listing.Refused, *refused)
		return listing, nil
	}
	scope := wire.Scope{Tenant: Tenant, Set: set.Set, Source: c.Name()}
	marker := ""
	if !c.Ability.Changes.Full {
		kept, err := c.Markers.Marker(ctx, scope)
		if err != nil {
			return listing, fmt.Errorf("the knowledge store could not give the resume marker of %s: %w", c.Name(), err)
		}
		marker = kept
	}
	listing, marker, err := c.pages(ctx, set, marker, listing)
	if errors.Is(err, connector.ErrGone) && marker != "" {
		listing, marker, err = c.pages(ctx, set, "", Listing{})
	}
	if err != nil {
		return listing, err
	}
	if !c.Ability.Changes.Full {
		listing.Marker = &MarkerToKeep{Markers: c.Markers, Scope: scope, Marker: marker}
	}
	return listing, nil
}

// pages reads every page from a marker. A marker the far side no longer knows gives ErrGone with the marker it was
// given, so the source reads again from the start as a whole listing, in which a document not listed is deleted.
func (c Connection) pages(
	ctx context.Context, set *plan.Step, marker string, listing Listing,
) (Listing, string, error) {
	from := marker
	for range maxPages {
		next, done, err := c.page(ctx, set, marker, &listing)
		if err != nil {
			return listing, from, err
		}
		marker = next
		if done {
			break
		}
	}
	return listing, marker, nil
}

// page reads one page of changes and every document it lists, and gives the marker after it and whether it was the
// last page.
func (c Connection) page(ctx context.Context, set *plan.Step, marker string, listing *Listing) (string, bool, error) {
	changes := c.Ability.Changes
	input := map[string]any{}
	if marker != "" {
		input[changes.Marker] = marker
	}
	if changes.Location != "" {
		input[changes.Location] = c.Source.Location
	}
	answer, err := c.Caller.Call(ctx, c.grant(changes.Tool), input)
	if err != nil {
		return marker, true, fmt.Errorf("connection %s: %w", c.Source.Connection, err)
	}
	fields, _ := answer.(map[string]any)
	items, _ := fields[changes.Items].([]any)
	for _, item := range items {
		if err := c.take(ctx, set, item, listing); err != nil {
			return marker, true, err
		}
	}
	return turn(changes, fields, marker, len(items))
}

// turn gives the marker after a page and whether it was the last: the done marker when the answer gives one, else
// the next one, the last page being one that lists nothing or gives no new marker.
func turn(changes connections.SourceChanges, fields map[string]any, marker string, listed int) (string, bool, error) {
	if done := markerIn(fields[changes.Done]); changes.Done != "" && done != "" {
		return done, true, nil
	}
	next := markerIn(fields[changes.Next])
	if next == "" || next == marker || listed == 0 {
		return firstOf(next, marker), true, nil
	}
	return next, false, nil
}

func firstOf(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

// markerIn reads a marker, or the token of a link that carries one as a parameter or as delta(token=...).
func markerIn(value any) string {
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
