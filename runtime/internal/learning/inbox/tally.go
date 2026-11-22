package inbox

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

// SQLTally is Tally over one SQL store's version 14 tables: one grouped query over learning_lessons, and one count of
// the entries whose newest version is learned and approved.
type SQLTally struct {
	DB *sql.DB
	// Q rewrites the ? placeholders for the engine.
	Q func(query string) string
}

// Lessons counts a tenant's lessons by state.
func (t SQLTally) Lessons(ctx context.Context, tenant string) (map[learning.State]int, error) {
	query := t.Q(`SELECT state, COUNT(*) FROM learning_lessons WHERE tenant = ? GROUP BY state`)
	rows, err := t.DB.QueryContext(ctx, query, tenant)
	if err != nil {
		return nil, fmt.Errorf("counting lessons: %w", err)
	}
	defer func() { _ = rows.Close() }()
	states := map[learning.State]int{}
	for rows.Next() {
		var state string
		var n int
		if err := rows.Scan(&state, &n); err != nil {
			return nil, fmt.Errorf("counting lessons: %w", err)
		}
		states[learning.State(state)] = n
	}
	return states, rows.Err()
}

// Live counts a tenant's learned entries whose newest version is approved.
func (t SQLTally) Live(ctx context.Context, tenant string) (int, error) {
	var n int
	err := t.DB.QueryRowContext(ctx, t.Q(`SELECT COUNT(*) FROM entry_versions v WHERE v.tenant = ? AND v.origin = 'learned'
		AND v.state = 'approved' AND v.version = (SELECT MAX(w.version) FROM entry_versions w WHERE w.tenant = v.tenant
		AND w.family = v.family AND w.set_name = v.set_name AND w.entry = v.entry)`), tenant).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("counting live learned entries: %w", err)
	}
	return n, nil
}
