// The things, keys and links of brain.Picture over brain_things, brain_keys and brain_links: the table, how a thing is
// read with its keys and links in two more queries per page, and the cursor of a listing.
package picturetable

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
)

// Table is the picture of every tenant over one database, of the kinds its settings name.
type Table struct {
	d        Dialect
	settings brain.Settings
	now      func() time.Time
	newID    func() string
}

var _ brain.Picture = (*Table)(nil)

// New gives the picture over the database the dialect names. A nil clock is the wall clock and a nil id maker draws
// random ids.
func New(d Dialect, settings brain.Settings, now func() time.Time, newID func() string) *Table {
	if now == nil {
		now = time.Now
	}
	if newID == nil {
		newID = randomID
	}
	return &Table{d: d, settings: settings, now: now, newID: newID}
}

func randomID() string {
	raw := make([]byte, 16)
	_, _ = rand.Read(raw)
	return hex.EncodeToString(raw)
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func nanos(at time.Time) int64 {
	return at.UnixNano()
}

func instant(n int64) time.Time {
	return time.Unix(0, n).UTC()
}

func failed(doing string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("the picture, %s: %w", doing, err)
}

const thingColumns = `id, grp, kind, state, holder_kind, holder, since, next, floor, data_class, updated`

func scanThing(rows interface{ Scan(...any) error }) (brain.Thing, error) {
	var (
		thing         brain.Thing
		group         string
		since, update int64
	)
	err := rows.Scan(&thing.ID, &group, &thing.Kind, &thing.State, &thing.Holder.Kind, &thing.Holder.Name, &since,
		&thing.Next, &thing.Floor, &thing.DataClass, &update)
	thing.Group, thing.Since, thing.Updated = brain.Group(group), instant(since), instant(update)
	return thing, err
}

func (t *Table) check(touch brain.Touch) error {
	kind, known := t.settings.Kinds[touch.Kind]
	if !known {
		return fmt.Errorf("%w: %q", brain.ErrUnknownKind, touch.Kind)
	}
	if touch.State != "" && !slices.Contains(kind.States, touch.State) {
		return fmt.Errorf("%w: %q of %q", brain.ErrUnknownState, touch.State, touch.Kind)
	}
	holders := []string{brain.HolderAgent, brain.HolderPerson, brain.HolderNobody}
	if touch.Holder != nil && !slices.Contains(holders, touch.Holder.Kind) {
		return fmt.Errorf("%w: %q", brain.ErrBadHolder, touch.Holder.Kind)
	}
	return nil
}

func marks(n int) string {
	return strings.TrimSuffix(strings.Repeat("?, ", n), ", ")
}

func (t *Table) attach(ctx context.Context, q queryer, tenant string, things []brain.Thing) error {
	if len(things) == 0 {
		return nil
	}
	args, at := []any{tenant}, map[string]int{}
	for n, thing := range things {
		args, at[thing.ID] = append(args, thing.ID), n
	}
	keys, err := q.QueryContext(ctx, t.d.Q(`SELECT thing, tool, name, value, personal FROM brain_keys
		WHERE tenant = ? AND thing IN (`+marks(len(things))+`) ORDER BY tool, name, value`), args...)
	if err != nil {
		return failed("reading keys", err)
	}
	for keys.Next() {
		var (
			id       string
			key      brain.Key
			personal int
		)
		if err = keys.Scan(&id, &key.Tool, &key.Name, &key.Value, &personal); err != nil {
			break
		}
		key.Personal = personal == 1
		things[at[id]].Keys = append(things[at[id]].Keys, key)
	}
	if err = closed(keys, err); err != nil {
		return failed("reading keys", err)
	}
	links, err := q.QueryContext(ctx, t.d.Q(`SELECT from_thing, to_thing FROM brain_links
		WHERE tenant = ? AND from_thing IN (`+marks(len(things))+`) ORDER BY to_thing`), args...)
	if err != nil {
		return failed("reading links", err)
	}
	for links.Next() {
		var from, to string
		if err = links.Scan(&from, &to); err != nil {
			break
		}
		things[at[from]].Links = append(things[at[from]].Links, to)
	}
	return failed("reading links", closed(links, err))
}

func closed(rows *sql.Rows, err error) error {
	if err == nil {
		err = rows.Err()
	}
	if shut := rows.Close(); err == nil {
		err = shut
	}
	return err
}

// Thing gives one thing with its keys and links.
func (t *Table) Thing(ctx context.Context, tenant, id string) (brain.Thing, bool, error) {
	thing, err := scanThing(t.d.DB.QueryRowContext(ctx, t.d.Q(`SELECT `+thingColumns+
		` FROM brain_things WHERE tenant = ? AND id = ?`), tenant, id))
	if errors.Is(err, sql.ErrNoRows) {
		return brain.Thing{}, false, nil
	}
	if err != nil {
		return brain.Thing{}, false, failed("reading a thing", err)
	}
	one := []brain.Thing{thing}
	err = t.attach(ctx, t.d.DB, tenant, one)
	return one[0], err == nil, err
}

// Things gives one page of the things a query matches, by id, and the cursor of the next page, empty on the last.
func (t *Table) Things(ctx context.Context, tenant string, q brain.Query) ([]brain.Thing, string, error) {
	limit := q.Limit
	if limit <= 0 {
		limit = brain.IntakePage
	}
	where, args := `tenant = ? AND id > ?`, []any{tenant, q.Cursor}
	for column, value := range map[string]string{"grp": string(q.Group), "kind": q.Kind, "state": q.State} {
		if value != "" {
			where, args = where+" AND "+column+" = ?", append(args, value)
		}
	}
	rows, err := t.d.DB.QueryContext(ctx, t.d.Q(`SELECT `+thingColumns+` FROM brain_things WHERE `+where+
		` ORDER BY id LIMIT ?`), append(args, limit+1)...)
	if err != nil {
		return nil, "", failed("listing things", err)
	}
	page := []brain.Thing{}
	for rows.Next() {
		var thing brain.Thing
		if thing, err = scanThing(rows); err != nil {
			break
		}
		page = append(page, thing)
	}
	if err = closed(rows, err); err != nil {
		return nil, "", failed("listing things", err)
	}
	next := ""
	if len(page) > limit {
		page, next = page[:limit], page[limit-1].ID
	}
	return page, next, t.attach(ctx, t.d.DB, tenant, page)
}

type keyBody struct {
	Tool     string `json:"tool"`
	Name     string `json:"name"`
	Value    string `json:"value"`
	Personal bool   `json:"personal"`
}

type holderBody struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

type touchBody struct {
	Kind   string      `json:"kind"`
	Keys   []keyBody   `json:"keys"`
	State  string      `json:"state"`
	Holder *holderBody `json:"holder"`
}

type happeningBody struct {
	ID       string      `json:"id"`
	Tool     string      `json:"tool"`
	SourceID string      `json:"sourceId"`
	At       time.Time   `json:"at"`
	FromKind string      `json:"fromKind"`
	FromName string      `json:"fromName"`
	What     string      `json:"what"`
	Touches  []touchBody `json:"touches"`
	Handler  string      `json:"handler"`
}

func encode(h brain.Happening) string {
	b := happeningBody{
		ID: h.ID, Tool: h.Tool, SourceID: h.SourceID, At: h.At, FromKind: h.FromKind, FromName: h.FromName,
		What: h.What, Handler: h.Handler, Touches: []touchBody{},
	}
	for _, touch := range h.Touches {
		t := touchBody{Kind: touch.Kind, State: touch.State, Keys: []keyBody{}}
		for _, key := range touch.Keys {
			t.Keys = append(t.Keys, keyBody(key))
		}
		if touch.Holder != nil {
			t.Holder = &holderBody{Kind: touch.Holder.Kind, Name: touch.Holder.Name}
		}
		b.Touches = append(b.Touches, t)
	}
	raw, _ := json.Marshal(b)
	return string(raw)
}

func decode(text string) (brain.Happening, bool) {
	var b happeningBody
	if json.Unmarshal([]byte(text), &b) != nil {
		return brain.Happening{}, false
	}
	h := brain.Happening{
		ID: b.ID, Tool: b.Tool, SourceID: b.SourceID, At: b.At, FromKind: b.FromKind, FromName: b.FromName,
		What: b.What, Handler: b.Handler,
	}
	for _, touch := range b.Touches {
		t := brain.Touch{Kind: touch.Kind, State: touch.State}
		for _, key := range touch.Keys {
			t.Keys = append(t.Keys, brain.Key(key))
		}
		if touch.Holder != nil {
			t.Holder = &brain.Holder{Kind: touch.Holder.Kind, Name: touch.Holder.Name}
		}
		h.Touches = append(h.Touches, t)
	}
	return h, true
}
