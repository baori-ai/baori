package learntable

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

// Cases is learning.CaseStore over learning_cases: the kept good cases and the cases that exposed a lesson, one per
// agent, run and sort. A case kept again is the newest, so its time never goes back behind the newest of its agent
// and sort even when the clock gives the same instant twice.
type Cases struct {
	D Dialect
	// Now is the clock a kept case is timed by.
	Now func() time.Time
}

var _ learning.CaseStore = Cases{}

// Keep keeps a case, replacing the case of the same agent, run and sort.
func (c Cases) Keep(ctx context.Context, tenant string, kept learning.Case) error {
	err := c.D.Tx(ctx, true, func(tx *sql.Tx) error {
		var newest int64
		if err := tx.QueryRowContext(ctx, c.D.Q(`SELECT COALESCE(MAX(at), 0) FROM learning_cases
			WHERE tenant = ? AND agent = ? AND sort = ?`), tenant, kept.Agent, kept.Sort).Scan(&newest); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, c.D.Q(`INSERT INTO learning_cases
			(tenant, agent, run, sort, input, answers, output, at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (tenant, agent, run, sort) DO UPDATE SET input = excluded.input,
			answers = excluded.answers, output = excluded.output, at = excluded.at`),
			tenant, kept.Agent, kept.Run, kept.Sort, textOf(kept.Input), textOf(kept.Answers), textOf(kept.Output),
			max(c.Now().UnixNano(), newest+1))
		return err
	})
	if err != nil {
		return fmt.Errorf("keeping the %s case of run %s: %w", kept.Sort, kept.Run, err)
	}
	return nil
}

// Cases gives an agent's cases of one sort, newest first, at most limit.
func (c Cases) Cases(ctx context.Context, tenant, agent, sort string, limit int) ([]learning.Case, error) {
	rows, err := c.D.DB.QueryContext(ctx, c.D.Q(`SELECT run, input, answers, output FROM learning_cases
		WHERE tenant = ? AND agent = ? AND sort = ? ORDER BY at DESC, run LIMIT ?`), tenant, agent, sort, max(limit, 0))
	if err != nil {
		return nil, fmt.Errorf("reading the %s cases of %s: %w", sort, agent, err)
	}
	defer func() { _ = rows.Close() }()
	found := []learning.Case{}
	for rows.Next() {
		var run, input, answers, output string
		if err := rows.Scan(&run, &input, &answers, &output); err != nil {
			return nil, fmt.Errorf("reading a %s case of %s: %w", sort, agent, err)
		}
		found = append(found, learning.Case{
			Agent: agent, Run: run, Sort: sort, Input: json.RawMessage(input), Answers: json.RawMessage(answers),
			Output: json.RawMessage(output),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading the %s cases of %s: %w", sort, agent, err)
	}
	return found, nil
}

func textOf(raw json.RawMessage) string {
	if len(raw) == 0 {
		return "null"
	}
	return string(raw)
}
