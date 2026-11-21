// Package linktable keeps the email approval links already used in the run database, so a link pressed on one guard
// replica reads as used on every other one and two submits racing on two replicas let exactly one through. A link is
// found by its random id and kept until an hour past its own expiry, after which the link is refused by its expiry
// before this table is read. Spending is one insert that does nothing when the id is there, the same statement in the
// embedded file and in Postgres. The table is made on first use, and a failed attempt is tried again on the next call,
// so replicas starting together never keep a lost race.
package linktable

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"
)

// keepUsed is how long a used link is kept past its expiry, so a clock a little behind on another replica still reads
// it as used.
const keepUsed = time.Hour

// Steps makes the used link table and its expiry index.
func Steps(nanos string) []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS mail_links_used (id TEXT PRIMARY KEY, until ` + nanos + ` NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS mail_links_used_until ON mail_links_used (until)`,
	}
}

// Down drops the used link table.
func Down() []string {
	return []string{`DROP TABLE IF EXISTS mail_links_used`}
}

// Dialect is what the store the table lives in gives it: the database, the placeholder rewriter of its engine, the
// type its times are kept as and the clock old links are purged by.
type Dialect struct {
	DB    *sql.DB
	Q     func(query string) string
	Nanos string
	Now   func() time.Time
}

// Table is the durable store of used links over one database.
type Table struct {
	d    Dialect
	mu   sync.Mutex
	made bool
}

// New gives the used link store over the database the dialect names.
func New(d Dialect) *Table {
	if d.Nanos == "" {
		d.Nanos = "INTEGER"
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	return &Table{d: d}
}

func (t *Table) ensure(ctx context.Context) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.made {
		return nil
	}
	for _, statement := range Steps(t.d.Nanos) {
		if _, err := t.d.DB.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("the store could not make the used link table: %w", err)
		}
	}
	t.made = true
	return nil
}

// Spend marks a link used until its expiry and says whether this was the first time, in one insert, purging links an
// hour past their expiry first.
func (t *Table) Spend(ctx context.Context, linkID string, until time.Time) (bool, error) {
	if err := t.ensure(ctx); err != nil {
		return false, err
	}
	purge := t.d.Now().Add(-keepUsed).UnixNano()
	if _, err := t.d.DB.ExecContext(ctx, t.d.Q(`DELETE FROM mail_links_used WHERE until < ?`), purge); err != nil {
		return false, fmt.Errorf("the store could not purge used links: %w", err)
	}
	done, err := t.d.DB.ExecContext(ctx, t.d.Q(`INSERT INTO mail_links_used (id, until) VALUES (?, ?)
		ON CONFLICT (id) DO NOTHING`), linkID, until.UnixNano())
	if err != nil {
		return false, fmt.Errorf("the store could not mark a link used: %w", err)
	}
	n, err := done.RowsAffected()
	return n == 1, err
}

// Used says whether a link was spent.
func (t *Table) Used(ctx context.Context, linkID string) (bool, error) {
	if err := t.ensure(ctx); err != nil {
		return false, err
	}
	var one int
	err := t.d.DB.QueryRowContext(ctx, t.d.Q(`SELECT 1 FROM mail_links_used WHERE id = ?`), linkID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("reading a used link: %w", err)
	}
	return true, nil
}
