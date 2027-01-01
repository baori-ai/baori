// Package runsearch builds the run search of both durable stores: the version 6 columns and indexes, the column
// changes each appended event makes, and the parameterised keyset query a search runs.
package runsearch

import (
	"strings"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Columns is the list a search reads, in Scan's order; who started the run follows it.
const Columns = `id, COALESCE(agent, ''), status, COALESCE(error_code, ''), created, COALESCE(finished, 0),
	cost_amount, COALESCE(currency, ''), tokens, cost_called, cost_unknown, ord, `

// Steps is schema version 6: the runs columns a search reads and one index per filter ending in the sort key.
// Older runs are marked unfilled, for the background fill.
func Steps(integer, float string) []string {
	return []string{
		`ALTER TABLE runs ADD COLUMN IF NOT EXISTS agent TEXT`,
		`ALTER TABLE runs ADD COLUMN IF NOT EXISTS error_code TEXT`,
		`ALTER TABLE runs ADD COLUMN IF NOT EXISTS finished ` + integer,
		`ALTER TABLE runs ADD COLUMN IF NOT EXISTS cost_amount ` + float + ` NOT NULL DEFAULT 0`,
		`ALTER TABLE runs ADD COLUMN IF NOT EXISTS currency TEXT`,
		`ALTER TABLE runs ADD COLUMN IF NOT EXISTS tokens ` + integer + ` NOT NULL DEFAULT 0`,
		`ALTER TABLE runs ADD COLUMN IF NOT EXISTS cost_called ` + integer + ` NOT NULL DEFAULT 0`,
		`ALTER TABLE runs ADD COLUMN IF NOT EXISTS cost_unknown ` + integer + ` NOT NULL DEFAULT 0`,
		`ALTER TABLE runs ADD COLUMN IF NOT EXISTS filled ` + integer + ` NOT NULL DEFAULT 0`,
		`CREATE INDEX IF NOT EXISTS runs_agent_created ON runs (agent, created, ord)`,
		`CREATE INDEX IF NOT EXISTS runs_status_created ON runs (status, created, ord)`,
		`CREATE INDEX IF NOT EXISTS runs_code_created ON runs (error_code, created, ord)`,
		`CREATE INDEX IF NOT EXISTS runs_created_ord ON runs (created, ord)`,
		`CREATE INDEX IF NOT EXISTS runs_unfilled ON runs (filled, ord)`,
	}
}

// Change is one statement an appended event makes to its run's columns.
type Change struct {
	SQL  string
	Args []any
}

// Changes are the column updates one event makes, in the transaction that appends it.
func Changes(runID string, event store.Event) []Change {
	var changes []Change
	if event.Type == events.TypeRunStarted {
		changes = append(changes, Change{`UPDATE runs SET agent = ?, filled = 1 WHERE id = ?`, []any{event.Agent, runID}})
	}
	switch {
	case event.Code != "":
		changes = append(changes, Change{`UPDATE runs SET error_code = ? WHERE id = ?`, []any{event.Code, runID}})
	case event.Type == events.TypeRunFinished && event.Outcome != events.OutcomeFailed:
		changes = append(changes, Change{`UPDATE runs SET error_code = NULL WHERE id = ?`, []any{runID}})
	}
	if event.Type == events.TypeRunFinished || event.Type == events.TypeRunError {
		changes = append(changes, Change{
			`UPDATE runs SET finished = ? WHERE id = ?`,
			[]any{event.Timestamp.UnixNano(), runID},
		})
	}
	if event.Type == events.TypeCustom && event.Name == events.NameModelAttempt {
		var cost store.RunCost
		cost.Add(event.Value)
		changes = append(changes, Change{
			`UPDATE runs SET cost_amount = cost_amount + ?, tokens = tokens + ?,
			cost_called = 1, cost_unknown = CASE WHEN ? = 1 THEN 1 ELSE cost_unknown END,
			currency = COALESCE(?, currency) WHERE id = ?`,
			[]any{cost.Amount, cost.Tokens, flag(cost.Unknown), orNull(cost.Currency), runID},
		})
	}
	return changes
}

func flag(on bool) int {
	if on {
		return 1
	}
	return 0
}

func orNull(text string) any {
	if text == "" {
		return nil
	}
	return text
}

// Fill is the statement that writes a run's columns from its summary, marking it filled, unless it is filled already.
func Fill(row store.RunRow) Change {
	var finished any
	if !row.Finished.IsZero() {
		finished = row.Finished.UnixNano()
	}
	return Change{`UPDATE runs SET agent = ?, error_code = ?, finished = ?, cost_amount = ?, currency = ?, tokens = ?,
		cost_called = ?, cost_unknown = ?, filled = 1 WHERE id = ? AND filled = 0`, []any{
		row.Agent, orNull(row.ErrorCode), finished, row.Cost.Amount, orNull(row.Cost.Currency), row.Cost.Tokens,
		flag(row.Cost.Called), flag(row.Cost.Unknown), row.ID,
	}}
}

// Search is the query of one search page: every filter a bound parameter, newest first by (created, ord), one row
// more than the page so the store knows a next page exists. actor is the expression that reads who started the run.
func Search(q store.RunQuery, actor string) (string, []any, error) {
	where, args := []string{"1 = 1"}, []any{}
	add := func(clause string, values ...any) {
		where = append(where, clause)
		args = append(args, values...)
	}
	for _, filter := range []struct{ column, value string }{
		{"agent", q.Agent}, {"status", q.Status}, {"error_code", q.Code},
	} {
		if filter.value != "" {
			add(filter.column+" = ?", filter.value)
		}
	}
	if !q.From.IsZero() {
		add("created >= ?", q.From.UnixNano())
	}
	if !q.To.IsZero() {
		add("created <= ?", q.To.UnixNano())
	}
	if len(q.Agents) > 0 {
		add("agent IN ("+strings.TrimSuffix(strings.Repeat("?, ", len(q.Agents)), ", ")+")", anyOf(q.Agents)...)
	}
	if q.Cursor != "" {
		created, order, err := store.ReadCursor(q.Cursor)
		if err != nil {
			return "", nil, err
		}
		add("(created < ? OR (created = ? AND ord < ?))", created, created, order)
	}
	args = append(args, q.Size()+1)
	return `SELECT ` + Columns + actor + ` FROM runs WHERE ` + strings.Join(where, " AND ") +
		` ORDER BY created DESC, ord DESC LIMIT ?`, args, nil
}

func anyOf(texts []string) []any {
	out := make([]any, len(texts))
	for i, text := range texts {
		out[i] = text
	}
	return out
}

// Codes is the query of the error codes list, counted per code, limited in size.
func Codes(agents []string) (string, []any) {
	where, args := "error_code IS NOT NULL", []any{}
	if len(agents) > 0 {
		where += " AND agent IN (" + strings.TrimSuffix(strings.Repeat("?, ", len(agents)), ", ") + ")"
		args = anyOf(agents)
	}
	return `SELECT error_code, COUNT(*) FROM runs WHERE ` + where + ` GROUP BY error_code`, args
}

// Down takes version 6 away again: its indexes, then its columns, so a guard that knows version 5 opens the store.
func Down() []string {
	statements := []string{}
	for _, index := range []string{
		"runs_agent_created", "runs_status_created", "runs_code_created", "runs_created_ord", "runs_unfilled",
	} {
		statements = append(statements, `DROP INDEX IF EXISTS `+index)
	}
	for _, column := range []string{
		"agent", "error_code", "finished", "cost_amount", "currency", "tokens", "cost_called", "cost_unknown", "filled",
	} {
		statements = append(statements, `ALTER TABLE runs DROP COLUMN `+column)
	}
	return statements
}
