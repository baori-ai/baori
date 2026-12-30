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
