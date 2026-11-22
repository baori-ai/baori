package inbox

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/hooks"
)

// Row is one learned entry version as the console's learned list draws it: where it came from, its evidence, who
// approved it and the version it is at, with the id its versions, undo and switch off are asked by.
type Row struct {
	ID         string          `json:"id"`
	Family     string          `json:"family"`
	Set        string          `json:"set"`
	Entry      string          `json:"entry"`
	Version    int             `json:"version"`
	Origin     string          `json:"origin"`
	State      string          `json:"state"`
	Lesson     string          `json:"lesson,omitempty"`
	Evidence   []string        `json:"evidence"`
	ApprovedBy string          `json:"approvedBy,omitempty"`
	WrittenBy  string          `json:"writtenBy,omitempty"`
	UndoOf     int             `json:"undoOf,omitempty"`
	At         time.Time       `json:"at"`
	Body       json.RawMessage `json:"body,omitempty"`
}

// RowOf is the row of one version.
func RowOf(v hooks.Version) Row {
	evidence := v.Provenance.Evidence
	if evidence == nil {
		evidence = []string{}
	}
	return Row{
		ID: v.Ref.ID(), Family: v.Ref.Family, Set: v.Ref.Set, Entry: v.Ref.Entry, Version: v.Version,
		Origin: string(v.Provenance.Origin), State: v.Provenance.State, Lesson: v.Provenance.Lesson, Evidence: evidence,
		ApprovedBy: v.Provenance.ApprovedBy, WrittenBy: v.Provenance.WrittenBy, UndoOf: v.UndoOf, At: v.At, Body: v.Body,
	}
}

func rowsOf(versions []hooks.Version) []Row {
	rows := make([]Row, 0, len(versions))
	for _, v := range versions {
		rows = append(rows, RowOf(v))
	}
	return rows
}

// learned serves one page of the learned list, of one set or of every set.
func (d Deps) learned(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	versions, next, err := d.Layer.Learned(r.Context(), d.tenant(r), query.Get("set"), query.Get("cursor"), PageSize)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": rowsOf(versions), "cursor": next})
}

// entryOf reads the entry a path names, refusing one of another tenant as though it did not exist.
func (d Deps) entryOf(r *http.Request) (hooks.EntryRef, error) {
	ref, err := hooks.ParseEntryRef(r.PathValue("id"))
	if err != nil {
		return hooks.EntryRef{}, err
	}
	if ref.Tenant != d.tenant(r) {
		return hooks.EntryRef{}, hooks.ErrNoEntry
	}
	return ref, nil
}

// versions serves an entry's kept versions, newest first.
func (d Deps) versions(w http.ResponseWriter, r *http.Request) {
	ref, err := d.entryOf(r)
	if err != nil {
		writeError(w, err)
		return
	}
	kept, err := d.Versions.List(r.Context(), ref, hooks.KeepVersions)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": rowsOf(kept)})
}

// entryMove is one change of a learned entry: undo or switch off.
type entryMove func(ctx context.Context, ref hooks.EntryRef, by string) (hooks.Version, error)

// undo restores an entry's previous version as a new version, for a person step-up confirmed for this call only.
func (d Deps) undo(w http.ResponseWriter, r *http.Request) {
	d.change(w, r, d.Layer.Undo)
}

// off switches a learned entry off as a new version, for a person step-up confirmed for this call only.
func (d Deps) off(w http.ResponseWriter, r *http.Request) {
	d.change(w, r, d.Layer.SwitchOff)
}

func (d Deps) change(w http.ResponseWriter, r *http.Request, move entryMove) {
	person, ok := confirmed(r)
	if !ok {
		writeError(w, ErrNoPerson)
		return
	}
	ref, err := d.entryOf(r)
	if err != nil {
		writeError(w, err)
		return
	}
	written, err := move(r.Context(), ref, person)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entry": RowOf(written)})
}
