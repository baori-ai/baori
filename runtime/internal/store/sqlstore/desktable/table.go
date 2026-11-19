// Package desktable is the front desk of one SQL store: one table front_desk keyed by scope and key, every row with an
// expiry, read through a filter on that expiry, written by single statements that treat an expired row as absent, and
// swept of expired rows in fixed batches through the expiry index.
package desktable

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
)

// Steps is version 11 of every SQL store: the front desk table and its expiry index, and an index on when a ticket
// answer was received, so the age-out of held early answers reads by index.
func Steps(integer string) []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS front_desk (scope TEXT NOT NULL, dkey TEXT NOT NULL, doc TEXT NOT NULL,
			tally ` + integer + ` NOT NULL DEFAULT 0, expires_at ` + integer + ` NOT NULL, PRIMARY KEY (scope, dkey))`,
		`CREATE INDEX IF NOT EXISTS front_desk_expires ON front_desk (expires_at)`,
		`CREATE INDEX IF NOT EXISTS ticket_answers_received ON ticket_answers (received)`,
	}
}

// Down takes version 11 away again: the front desk table and the received index. Nothing on the desk is the only
// copy, so the step down is never refused.
func Down() []string {
	return []string{`DROP INDEX IF EXISTS ticket_answers_received`, `DROP TABLE IF EXISTS front_desk`}
}

// Dialect is what the store the table lives in gives it.
type Dialect struct {
	DB *sql.DB
	// Q rewrites the ? placeholders for the engine.
	Q func(query string) string
	// Hex keeps every scope and key as hex, for an engine whose text refuses the NUL a name may hold.
	Hex bool
	// Now is the clock seam: an item at or past its expiry by it is absent.
	Now func() time.Time
}

// Table is the front desk over one database.
type Table struct {
	d Dialect
}

// New gives the front desk over the database the dialect names.
func New(d Dialect) *Table {
	return &Table{d: d}
}

var _ frontdesk.Desk = (*Table)(nil)

func (t *Table) text(s string) string {
	if t.d.Hex {
		return "hex:" + hex.EncodeToString([]byte(s))
	}
	return s
}

func (t *Table) where(key frontdesk.Key) (string, string) {
	return t.text(key.Scope()), t.text(key.Name)
}

func unreachable(what string, err error) error {
	return fmt.Errorf("%w: %s: %w", frontdesk.ErrUnreachable, what, err)
}

// Put keeps an item in one statement; an only-if-absent put overwrites only an expired row.
func (t *Table) Put(ctx context.Context, put frontdesk.Put) (frontdesk.Outcome, error) {
	if err := frontdesk.CheckPut(put); err != nil {
		return "", err
	}
	now := t.d.Now()
	if err := t.sweep(ctx, now); err != nil {
		return "", err
	}
	scope, name := t.where(put.Item.Key)
	query := `INSERT INTO front_desk (scope, dkey, doc, tally, expires_at) VALUES (?, ?, ?, 0, ?)
		ON CONFLICT (scope, dkey) DO UPDATE SET doc = excluded.doc, tally = 0, expires_at = excluded.expires_at`
	args := []any{scope, name, string(put.Item.Value), put.Item.ExpiresAt.UnixNano()}
	if put.OnlyIfAbsent {
		query += ` WHERE front_desk.expires_at <= ?`
		args = append(args, now.UnixNano())
	}
	done, err := t.d.DB.ExecContext(ctx, t.d.Q(query), args...)
	if err != nil {
		return "", unreachable("putting an item", err)
	}
	changed, err := done.RowsAffected()
	if err != nil {
		return "", unreachable("putting an item", err)
	}
	if changed == 0 {
		return frontdesk.Exists, nil
	}
	return frontdesk.Written, nil
}

// Get reads a live item by its key, filtering on the expiry in the same keyed lookup.
func (t *Table) Get(ctx context.Context, key frontdesk.Key) (frontdesk.Item, bool, error) {
	if err := frontdesk.Check(key); err != nil {
		return frontdesk.Item{}, false, err
	}
	scope, name := t.where(key)
	var doc string
	var tally, expires int64
	err := t.d.DB.QueryRowContext(ctx, t.d.Q(`SELECT doc, tally, expires_at FROM front_desk
		WHERE scope = ? AND dkey = ? AND expires_at > ?`), scope, name, t.d.Now().UnixNano()).Scan(&doc, &tally, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return frontdesk.Item{}, false, nil
	}
	if err != nil {
		return frontdesk.Item{}, false, unreachable("reading an item", err)
	}
	item := frontdesk.Item{Key: key, Count: tally, ExpiresAt: time.Unix(0, expires).UTC()}
	if doc != "" {
		item.Value = []byte(doc)
	}
	return item, true, nil
}

// Delete removes an item by its key.
func (t *Table) Delete(ctx context.Context, key frontdesk.Key) error {
	if err := frontdesk.Check(key); err != nil {
		return err
	}
	scope, name := t.where(key)
	_, err := t.d.DB.ExecContext(ctx, t.d.Q(`DELETE FROM front_desk WHERE scope = ? AND dkey = ?`), scope, name)
	if err != nil {
		return unreachable("deleting an item", err)
	}
	return nil
}

// Swap is one conditional statement: an update, or a delete when next is nil, of the row only while it is live and
// holds exactly the value and expiry expected.
func (t *Table) Swap(ctx context.Context, key frontdesk.Key, was frontdesk.Match, next *frontdesk.Item) (bool, error) {
	if err := frontdesk.CheckSwap(key, next); err != nil {
		return false, err
	}
	scope, name := t.where(key)
	match := []any{scope, name, string(was.Value), was.ExpiresAt.UnixNano(), t.d.Now().UnixNano()}
	query := `DELETE FROM front_desk`
	args := match
	if next != nil {
		query = `UPDATE front_desk SET doc = ?, tally = 0, expires_at = ?`
		args = append([]any{string(next.Value), next.ExpiresAt.UnixNano()}, match...)
	}
	done, err := t.d.DB.ExecContext(ctx, t.d.Q(query+
		` WHERE scope = ? AND dkey = ? AND doc = ? AND expires_at = ? AND expires_at > ?`), args...)
	if err != nil {
		return false, unreachable("swapping an item", err)
	}
	changed, err := done.RowsAffected()
	if err != nil {
		return false, unreachable("swapping an item", err)
	}
	return changed == 1, nil
}

// Increment is one insert-or-increment statement: a live row counts on and keeps its expiry, a missing or expired
// one starts at by with the expiry given.
func (t *Table) Increment(ctx context.Context, key frontdesk.Key, by int64, expiresAt time.Time) (int64, error) {
	if err := frontdesk.CheckIncrement(key, expiresAt); err != nil {
		return 0, err
	}
	now := t.d.Now().UnixNano()
	if err := t.sweep(ctx, t.d.Now()); err != nil {
		return 0, err
	}
	scope, name := t.where(key)
	var count int64
	err := t.d.DB.QueryRowContext(ctx, t.d.Q(`INSERT INTO front_desk (scope, dkey, doc, tally, expires_at)
		VALUES (?, ?, '', ?, ?) ON CONFLICT (scope, dkey) DO UPDATE SET
		tally = CASE WHEN front_desk.expires_at <= ? THEN excluded.tally ELSE front_desk.tally + excluded.tally END,
		expires_at = CASE WHEN front_desk.expires_at <= ? THEN excluded.expires_at ELSE front_desk.expires_at END
		RETURNING tally`), scope, name, by, expiresAt.UnixNano(), now, now).Scan(&count)
	if err != nil {
		return 0, unreachable("counting an item", err)
	}
	return count, nil
}

// sweep deletes at most one batch of expired rows, oldest expiry first, through the expiry index.
func (t *Table) sweep(ctx context.Context, now time.Time) error {
	_, err := t.d.DB.ExecContext(ctx, t.d.Q(`DELETE FROM front_desk WHERE expires_at <= ? AND (scope, dkey) IN
		(SELECT scope, dkey FROM front_desk WHERE expires_at <= ? ORDER BY expires_at LIMIT ?)`),
		now.UnixNano(), now.UnixNano(), frontdesk.SweepBatch)
	if err != nil {
		return unreachable("sweeping expired items", err)
	}
	return nil
}
