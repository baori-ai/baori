package learntable

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Teaching is one correction a person taught Momo about a run, kept until a lesson uses it.
type Teaching struct {
	ID         string
	Agent      string
	Run        string
	Correction string
	TaughtBy   string
	At         time.Time
	Used       bool
}

// Teach keeps the corrections a person taught in learning_teach, by tenant.
type Teach struct {
	D Dialect
}

// Add keeps a correction; a second correction of the same id is an error, never a replacement.
func (t Teach) Add(ctx context.Context, tenant string, c Teaching) error {
	err := t.D.Tx(ctx, true, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, t.D.Q(`INSERT INTO learning_teach
			(tenant, id, agent, run, correction, taught_by, at, used) VALUES (?, ?, ?, ?, ?, ?, ?, 0)`),
			tenant, c.ID, c.Agent, c.Run, c.Correction, c.TaughtBy, c.At.UnixNano())
		return err
	})
	if err != nil {
		return fmt.Errorf("keeping the correction %s: %w", c.ID, err)
	}
	return nil
}

// Unused gives an agent's corrections no lesson used yet, oldest first.
func (t Teach) Unused(ctx context.Context, tenant, agent string) ([]Teaching, error) {
	rows, err := t.D.DB.QueryContext(ctx, t.D.Q(`SELECT id, agent, run, correction, taught_by, at FROM learning_teach
		WHERE tenant = ? AND agent = ? AND used = 0 ORDER BY at, id`), tenant, agent)
	if err != nil {
		return nil, fmt.Errorf("reading the corrections of %s: %w", agent, err)
	}
	defer func() { _ = rows.Close() }()
	found := []Teaching{}
	for rows.Next() {
		var c Teaching
		var nanos int64
		if err := rows.Scan(&c.ID, &c.Agent, &c.Run, &c.Correction, &c.TaughtBy, &nanos); err != nil {
			return nil, fmt.Errorf("reading a correction: %w", err)
		}
		c.At = time.Unix(0, nanos).UTC()
		found = append(found, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading the corrections of %s: %w", agent, err)
	}
	return found, nil
}

// Use marks a correction used and says whether it moved: only the first call on an unused correction does.
func (t Teach) Use(ctx context.Context, tenant, id string) (bool, error) {
	var moved int64
	err := t.D.Tx(ctx, true, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, t.D.Q(`UPDATE learning_teach SET used = 1
			WHERE tenant = ? AND id = ? AND used = 0`), tenant, id)
		if err == nil {
			moved, err = result.RowsAffected()
		}
		return err
	})
	if err != nil {
		return false, fmt.Errorf("using the correction %s: %w", id, err)
	}
	return moved == 1, nil
}
