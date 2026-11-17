package statements

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// codeReadOnly is SQLSTATE 25006, read_only_sql_transaction: a write inside a READ ONLY transaction.
const codeReadOnly = "25006"

// grace is how long past a statement's own time limit the guard waits for the database before it gives up.
const grace = 2 * time.Second

// call is one statement call: its tool, its statement, its database handle, the secrets taken out of what it says and
// the dialect of its database.
type call struct {
	tool      connections.Tool
	name      string
	statement connections.Statement
	db        *sql.DB
	secrets   connector.Secrets
	logger    *slog.Logger
	dialect   dialect
}

// dialect is what differs between the databases a statement runs on: the lines that open its transaction with its
// time limits, how a database refusal reads, how a column is decoded and how a parameter is bound.
type dialect interface {
	transport() string
	opening(write bool, millis int64) []string
	database(err error) (refusal, bool)
	decode(kind string, value any) any
	bound(kind string, value any) (any, bool)
}

// refusal is a database's own refusal: its SQLSTATE, its message, and whether it is the READ ONLY refusal or the
// statement's own time limit.
type refusal struct {
	code     string
	message  string
	readOnly bool
	timedOut bool
}

// postgresDialect opens a statement's transaction with SET LOCAL limits, which end with it.
type postgresDialect struct{}

func (postgresDialect) transport() string { return "postgres" }

func (postgresDialect) opening(write bool, millis int64) []string {
	mode := "BEGIN READ ONLY"
	if write {
		mode = "BEGIN READ WRITE"
	}
	return []string{
		mode,
		fmt.Sprintf("SET LOCAL statement_timeout = %d", millis),
		fmt.Sprintf("SET LOCAL idle_in_transaction_session_timeout = %d", millis),
	}
}

func (postgresDialect) database(err error) (refusal, bool) {
	var database *pgconn.PgError
	if !errors.As(err, &database) {
		return refusal{}, false
	}
	return refusal{code: database.Code, message: database.Message, readOnly: database.Code == codeReadOnly}, true
}

func (postgresDialect) decode(kind string, value any) any { return decoded(kind, value) }

func (postgresDialect) bound(kind string, value any) (any, bool) {
	return boundValue(kind, value), true
}

func (c *call) run(ctx context.Context, args []any) (map[string]any, error) {
	limit := time.Duration(c.statement.Timeout) * time.Millisecond
	ctx, cancel := context.WithTimeout(ctx, limit+grace)
	defer cancel()
	conn, err := c.db.Conn(ctx)
	if err != nil {
		return nil, stated(fmt.Errorf("connection %s did not answer or refused to sign in, so nothing ran; check "+
			"that the database is up and the url in the environment is right", c.tool.Connection))
	}
	defer func() { _ = conn.Close() }()
	if c.tool.Access != plan.AccessWrite {
		return c.read(ctx, conn, args)
	}
	return c.write(ctx, conn, args)
}

// begin opens the statement's own transaction and sets its time limits the way its dialect does.
func (c *call) begin(ctx context.Context, conn *sql.Conn, write bool) error {
	for _, line := range c.dialect.opening(write, c.statement.Timeout) {
		if _, err := conn.ExecContext(ctx, line); err != nil {
			return c.refused(ctx, err)
		}
	}
	return nil
}

func rollback(ctx context.Context, conn *sql.Conn) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), grace)
	defer cancel()
	_, _ = conn.ExecContext(ctx, "ROLLBACK")
}

func (c *call) read(ctx context.Context, conn *sql.Conn, args []any) (map[string]any, error) {
	defer rollback(ctx, conn)
	if err := c.begin(ctx, conn, false); err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, c.statement.SQL, args...)
	if err != nil {
		return nil, c.refused(ctx, err)
	}
	found, err := c.collect(ctx, rows)
	if err != nil {
		return nil, err
	}
	return map[string]any{"rows": found, "rowCount": len(found)}, nil
}

func (c *call) write(ctx context.Context, conn *sql.Conn, args []any) (map[string]any, error) {
	if err := c.begin(ctx, conn, true); err != nil {
		rollback(ctx, conn)
		return nil, err
	}
	found, count, err := c.change(ctx, conn, args)
	if err != nil {
		rollback(ctx, conn)
		return nil, err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		if _, ok := c.dialect.database(err); ok {
			return nil, c.refused(ctx, err)
		}
		return nil, fmt.Errorf("connection %s: the answer to the COMMIT of the statement %s was lost, so whether it "+
			"wrote is unknown", c.tool.Connection, c.name)
	}
	return map[string]any{"rows": found, "rowCount": count}, nil
}

// change runs a write: one that declares columns reads the rows it returns, and one that declares none counts the
// rows it changed.
func (c *call) change(ctx context.Context, conn *sql.Conn, args []any) ([]map[string]any, int64, error) {
	if len(c.statement.Columns) > 0 {
		rows, err := conn.QueryContext(ctx, c.statement.SQL, args...)
		if err != nil {
			return nil, 0, c.refused(ctx, err)
		}
		found, err := c.collect(ctx, rows)
		return found, int64(len(found)), err
	}
	result, err := conn.ExecContext(ctx, c.statement.SQL, args...)
	if err != nil {
		return nil, 0, c.refused(ctx, err)
	}
	count, _ := result.RowsAffected()
	return []map[string]any{}, count, nil
}

// refused is the stated failure of a statement the database or the deadline stopped, nothing written: a write in a
// READ ONLY transaction named as a mislabelled statement, a database refusal in its own words marked untrusted, or a
// time limit passed.
func (c *call) refused(ctx context.Context, err error) error {
	database, ok := c.dialect.database(err)
	switch {
	case ok && database.readOnly:
		return &connector.Failure{Cause: ErrMislabelled, Message: fmt.Sprintf("%v: connection %s: the statement %s "+
			"is marked read, and the database refused the write it holds inside the READ ONLY transaction (SQLSTATE "+
			"25006). Mark it write, or change its SQL", ErrMislabelled, c.tool.Connection, c.name)}
	case ok && !database.timedOut:
		return &connector.Failure{Untrusted: true, Message: fmt.Sprintf("connection %s: the database refused the "+
			"statement %s, so nothing was written: %s (SQLSTATE %s)", c.tool.Connection, c.name, database.message,
			database.code)}
	case ok || ctx.Err() != nil:
		return stated(fmt.Errorf("connection %s: the statement %s ran past its time limit of %dms and was stopped, "+
			"so nothing was written", c.tool.Connection, c.name, c.statement.Timeout))
	}
	return stated(fmt.Errorf("connection %s: the statement %s did not complete, so nothing was written",
		c.tool.Connection, c.name))
}
