package runsearch

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// Recorded is one text field of a run's document with no quotes, given the expression that reads it as JSON text.
func Recorded(field string) string { return `TRIM(` + field + `, '"')` }

// Pinned counts the runs that are not finished by the release they started on, in one query that takes the digest out
// of each run's document inside the database, so no input or result leaves it. It reads one release more than the
// limit and the runs with none, which come first.
func (db DB) Pinned(ctx context.Context, digest string) (store.PinnedRuns, error) {
	statuses := store.Unfinished()
	args := make([]any, len(statuses))
	for i, status := range statuses {
		args[i] = status
	}
	rows, err := db.Query.QueryContext(ctx, db.Rewrite(`SELECT digest, COUNT(*), MIN(created) FROM (SELECT `+
		Recorded(digest)+` AS digest, created FROM runs WHERE status IN (?`+strings.Repeat(", ?", len(args)-1)+
		`)) AS unfinished GROUP BY digest ORDER BY CASE WHEN digest = '' THEN 0 ELSE 1 END, MIN(created), digest LIMIT `+
		strconv.Itoa(store.PinnedLimit+2)), args...)
	if err != nil {
		return store.PinnedRuns{}, fmt.Errorf("counting the runs that are not finished: %w", err)
	}
	defer func() { _ = rows.Close() }()
	counted := []store.PinnedRelease{}
	for rows.Next() {
		var one store.PinnedRelease
		var oldest int64
		if err := rows.Scan(&one.Digest, &one.Runs, &oldest); err != nil {
			return store.PinnedRuns{}, fmt.Errorf("counting the runs that are not finished: %w", err)
		}
		one.Oldest = time.Unix(0, oldest).UTC()
		counted = append(counted, one)
	}
	return store.PinnedOf(counted), rows.Err()
}

// Page is one page of runs by id: those after an id, at most a limit.
type Page struct {
	After string
	Limit int
}

// On lists the ids of the runs that are not finished and started on a release. field reads the release of a run.
func (db DB) On(ctx context.Context, field, digest string, page Page) ([]string, error) {
	args := []any{digest, page.After}
	for _, status := range store.Unfinished() {
		args = append(args, status)
	}
	rows, err := db.Query.QueryContext(ctx, db.Rewrite(`SELECT id FROM runs WHERE `+Recorded(field)+
		` = ? AND id > ? AND status IN (?`+strings.Repeat(", ?", len(args)-3)+`) ORDER BY id LIMIT `+
		strconv.Itoa(page.Limit)), args...)
	if err != nil {
		return nil, fmt.Errorf("listing the runs of a release: %w", err)
	}
	defer func() { _ = rows.Close() }()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("listing the runs of a release: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
