package runsearch

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// Queryer is the database a search reads.
type Queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// DB is a database, how it writes its placeholders and how it reads who started a run out of the run's document.
type DB struct {
	Query   Queryer
	Rewrite func(string) string
	Actor   string
}

// scanRow reads one row. A run whose document cannot be read has no actor, and the page says that it is not recorded.
func scanRow(rows *sql.Rows) (store.RunRow, error) {
	var row store.RunRow
	var created, finished int64
	var called, unknown int
	var actor string
	err := rows.Scan(&row.ID, &row.Agent, &row.Status, &row.ErrorCode, &created, &finished, &row.Cost.Amount,
		&row.Cost.Currency, &row.Cost.Tokens, &called, &unknown, &row.Order, &actor)
	row.Created = time.Unix(0, created).UTC()
	if finished != 0 {
		row.Finished = time.Unix(0, finished).UTC()
	}
	row.Cost.Called, row.Cost.Unknown = called == 1, unknown == 1
	_ = json.Unmarshal([]byte(actor), &row.Actor)
	return row, err
}

// Page runs one search and gives its page.
func (db DB) Page(ctx context.Context, q store.RunQuery) (store.RunPage, error) {
	query, args, err := Search(q, db.Actor)
	if err != nil {
		return store.RunPage{}, err
	}
	rows, err := db.Query.QueryContext(ctx, db.Rewrite(query), args...)
	if err != nil {
		return store.RunPage{}, fmt.Errorf("searching runs: %w", err)
	}
	defer func() { _ = rows.Close() }()
	page := store.RunPage{Runs: []store.RunRow{}}
	for rows.Next() {
		row, err := scanRow(rows)
		if err != nil {
			return store.RunPage{}, fmt.Errorf("searching runs: %w", err)
		}
		if len(page.Runs) == q.Size() {
			page.Next = store.CursorOf(page.Runs[len(page.Runs)-1])
			break
		}
		page.Runs = append(page.Runs, row)
	}
	return page, rows.Err()
}

// CodeCounts lists the error codes seen, with their run counts.
func (db DB) CodeCounts(ctx context.Context, agents []string) ([]store.CodeCount, error) {
	query, args := Codes(agents)
	rows, err := db.Query.QueryContext(ctx, db.Rewrite(query), args...)
	if err != nil {
		return nil, fmt.Errorf("listing error codes: %w", err)
	}
	defer func() { _ = rows.Close() }()
	counts := map[string]int{}
	for rows.Next() {
		var code string
		var runs int
		if err := rows.Scan(&code, &runs); err != nil {
			return nil, fmt.Errorf("listing error codes: %w", err)
		}
		counts[code] = runs
	}
	return store.SortCodes(counts), rows.Err()
}

// Unfilled lists the ids of up to batch runs stored before version 6 whose columns are not yet filled, oldest first.
func (db DB) Unfilled(ctx context.Context, batch int) ([]string, error) {
	rows, err := db.Query.QueryContext(ctx, db.Rewrite(`SELECT id FROM runs WHERE filled = 0 ORDER BY ord LIMIT ?`),
		batch)
	if err != nil {
		return nil, fmt.Errorf("listing runs to fill: %w", err)
	}
	defer func() { _ = rows.Close() }()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("listing runs to fill: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
