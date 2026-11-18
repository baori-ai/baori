package spendtable

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Dialect is what the store the tables live in gives them.
type Dialect struct {
	DB *sql.DB
	// Tx runs one transaction; a durable one is on disk before it returns.
	Tx func(ctx context.Context, durable bool, fn func(*sql.Tx) error) error
	// Q rewrites the ? placeholders for the engine.
	Q func(query string) string
	// ForUpdate locks the month row a write reads; empty where the transaction already holds the write lock.
	ForUpdate string
	// LockWait bounds how long a write waits for the month row; empty where the engine has its own busy timeout.
	LockWait string
}

// Table is the month spend over one database.
type Table struct {
	d Dialect
}

var _ store.Spend = (*Table)(nil)

// New gives the month spend over the database the dialect names.
func New(d Dialect) *Table {
	return &Table{d: d}
}

const nanosPerUnit = 1e9

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func background() context.Context {
	return context.Background()
}

func failed(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("keeping the month spend: %w", err)
}

// Reserve inserts the month row when it is missing, locks it, reads the settled total and the open reservations, and
// writes the reservation when it fits, all in one durable transaction.
func (t *Table) Reserve(e store.SpendEntry, fits func(store.MonthTotal) bool) (store.MonthTotal, bool, error) {
	var total store.MonthTotal
	held := false
	err := t.d.Tx(background(), true, func(tx *sql.Tx) error {
		if err := t.hold(tx, e.Agent, e.Month); err != nil {
			return err
		}
		var err error
		if total, err = t.read(tx, e.Agent, e.Month, t.d.ForUpdate); err != nil {
			return err
		}
		if !fits(total) {
			return nil
		}
		e.Format, e.Kind = store.SpendFormat, store.SpendReserve
		doc, err := json.Marshal(e)
		if err == nil {
			_, err = tx.ExecContext(background(), t.d.Q(`INSERT INTO spend_calls (agent, month, call, open, doc)
				VALUES (?, ?, ?, 1, ?) ON CONFLICT (agent, month, call) DO UPDATE SET doc = excluded.doc
				WHERE spend_calls.open = 1`), e.Agent, e.Month, e.Call, string(doc))
		}
		held = err == nil
		return failed(err)
	})
	return total, held && err == nil, err
}

// Append records a settlement, a release, a started step or a stretch of run time.
func (t *Table) Append(e store.SpendEntry) error {
	switch e.Kind {
	case store.SpendStep:
		return t.bump(e.Agent, e.Month, `steps = steps + 1`)
	case store.SpendTime:
		return t.bump(e.Agent, e.Month, `millis = millis + ?`, e.Millis)
	case store.SpendSettle, store.SpendRelease:
		return t.d.Tx(background(), true, func(tx *sql.Tx) error { return t.close(tx, e) })
	}
	return fmt.Errorf("the month spend has no entry kind %q", e.Kind)
}

// Month reads an agent's total for one UTC calendar month.
func (t *Table) Month(agent, month string) (store.MonthTotal, error) {
	return t.read(t.d.DB, agent, month, "")
}

func (t *Table) hold(tx *sql.Tx, agent, month string) error {
	if t.d.LockWait != "" {
		if _, err := tx.ExecContext(background(), t.d.LockWait); err != nil {
			return failed(err)
		}
	}
	_, err := tx.ExecContext(background(), t.d.Q(`INSERT INTO spend_months (agent, month, nanos, currency, tokens_in,
		tokens_out, cache_write, cache_read, counted, steps, millis) VALUES (?, ?, 0, '', 0, 0, 0, 0, 0, 0, 0)
		ON CONFLICT (agent, month) DO NOTHING`), agent, month)
	return failed(err)
}

func (t *Table) bump(agent, month, set string, args ...any) error {
	return t.d.Tx(background(), true, func(tx *sql.Tx) error {
		if err := t.hold(tx, agent, month); err != nil {
			return err
		}
		_, err := tx.ExecContext(background(), t.d.Q(`UPDATE spend_months SET `+set+` WHERE agent = ? AND month = ?`),
			append(args, agent, month)...)
		return failed(err)
	})
}

// close ends a call's reservation in the month it was reserved in; only a call that changes from open to closed, or
// one never reserved and not seen before, adds its settled cost.
func (t *Table) close(tx *sql.Tx, e store.SpendEntry) error {
	month, counts, err := t.closing(tx, e)
	if err != nil || !counts || e.Kind == store.SpendRelease {
		return err
	}
	if err := t.hold(tx, e.Agent, month); err != nil {
		return err
	}
	settled, err := t.settled(tx, e.Agent, month, t.d.ForUpdate)
	if err != nil {
		return err
	}
	settled.Add(e.Cost)
	return t.write(tx, e.Agent, month, settled.Total())
}

func (t *Table) closing(tx *sql.Tx, e store.SpendEntry) (string, bool, error) {
	if e.Call == "" {
		return e.Month, true, nil
	}
	var month string
	err := tx.QueryRowContext(background(), t.d.Q(`UPDATE spend_calls SET open = 0 WHERE agent = ? AND call = ?
		AND open = 1 RETURNING month`), e.Agent, e.Call).Scan(&month)
	if err == nil {
		return month, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", false, failed(err)
	}
	e.Format = store.SpendFormat
	doc, err := json.Marshal(e)
	if err != nil {
		return "", false, failed(err)
	}
	result, err := tx.ExecContext(background(), t.d.Q(`INSERT INTO spend_calls (agent, month, call, open, doc)
		SELECT CAST(? AS TEXT), CAST(? AS TEXT), CAST(? AS TEXT), 0, CAST(? AS TEXT) WHERE NOT EXISTS
		(SELECT 1 FROM spend_calls WHERE agent = ? AND call = ?) ON CONFLICT (agent, month, call) DO NOTHING`),
		e.Agent, e.Month, e.Call, string(doc), e.Agent, e.Call)
	if err != nil {
		return "", false, failed(err)
	}
	added, err := result.RowsAffected()
	return e.Month, added == 1, failed(err)
}

func (t *Table) write(tx *sql.Tx, agent, month string, total *events.Cost) error {
	nanos, currency, counted := int64(0), "", 0
	if total == nil {
		total = &events.Cost{}
	} else {
		counted = 1
	}
	if total.Money != nil {
		nanos, currency = int64(math.Round(total.Money.Amount*nanosPerUnit)), total.Money.Currency
	}
	_, err := tx.ExecContext(background(), t.d.Q(`UPDATE spend_months SET nanos = ?, currency = ?, tokens_in = ?,
		tokens_out = ?, cache_write = ?, cache_read = ?, counted = ? WHERE agent = ? AND month = ?`), nanos, currency,
		total.TokensIn, total.TokensOut, total.CacheWriteTokens, total.CacheReadTokens, counted, agent, month)
	return failed(err)
}

// settled reads the month row's settled total; a missing row has none.
func (t *Table) settled(q queryer, agent, month, lock string) (scope.Tally, error) {
	var tally scope.Tally
	_, err := t.row(q, agent, month, lock, &tally)
	return tally, err
}

func (t *Table) row(q queryer, agent, month, lock string, tally *scope.Tally) (store.MonthTotal, error) {
	var (
		nanos                       int64
		currency                    string
		in, out, write, read, count int
		total                       store.MonthTotal
		millis                      int64
	)
	err := q.QueryRowContext(background(), t.d.Q(`SELECT nanos, currency, tokens_in, tokens_out, cache_write,
		cache_read, counted, steps, millis FROM spend_months WHERE agent = ? AND month = ?`+lock), agent, month).Scan(
		&nanos, &currency, &in, &out, &write, &read, &count, &total.Steps, &millis)
	if errors.Is(err, sql.ErrNoRows) {
		return total, nil
	}
	if err != nil {
		return total, failed(err)
	}
	if count == 1 {
		cost := &events.Cost{TokensIn: in, TokensOut: out, CacheWriteTokens: write, CacheReadTokens: read}
		if currency != "" {
			cost.Money = &plan.Money{Amount: float64(nanos) / nanosPerUnit, Currency: currency}
		}
		tally.Add(cost)
	}
	total.Time = time.Duration(millis) * time.Millisecond
	return total, nil
}

// read gives the month total: the settled row and every open reservation at its worst case. A reservation that
// cannot be read leaves the whole month unreadable.
func (t *Table) read(q queryer, agent, month, lock string) (store.MonthTotal, error) {
	var tally scope.Tally
	total, err := t.row(q, agent, month, lock, &tally)
	if err != nil {
		return total, err
	}
	rows, err := q.QueryContext(background(), t.d.Q(`SELECT doc FROM spend_calls WHERE agent = ? AND month = ?
		AND open = 1`), agent, month)
	if err != nil {
		return total, failed(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var doc string
		var held store.SpendEntry
		if err := rows.Scan(&doc); err != nil {
			return total, failed(err)
		}
		if err := json.Unmarshal([]byte(doc), &held); err != nil || held.Format != store.SpendFormat {
			return total, fmt.Errorf("%w: a reservation of %s in %s holds format %d, and this guard reads format %d",
				store.ErrSpendUnreadable, agent, month, held.Format, store.SpendFormat)
		}
		tally.Add(held.Cost)
	}
	if err := rows.Err(); err != nil {
		return total, failed(err)
	}
	total.Cost = tally.Total()
	return total, nil
}
