package statements

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
)

const (
	rigConn        = "orders"
	rigHost        = "db.internal.example"
	rigKey         = "ORDERS_DATABASE_URL"
	rigPassword    = "planted-pass-7"
	rigURL         = "postgres://ann:" + rigPassword + "@" + rigHost + ":6432/shop?sslmode=disable"
	findSQL        = "SELECT id, status FROM orders WHERE status = $1"
	colStatus      = "status"
	typeText       = "text"
	typeBigint     = "bigint"
	valueOpen      = "open"
	lineCommit     = "COMMIT"
	lineBack       = "ROLLBACK"
	driverPostgres = "postgres"
)

// server is a Postgres server held in memory behind the database/sql driver boundary: it records every command and
// its bound values, answers the rows it holds and may refuse a command that starts with a given text.
type server struct {
	mu       sync.Mutex
	ran      []string
	bound    [][]any
	columns  []string
	rows     [][]driver.Value
	refuse   map[string]error
	affected int64
	slow     bool
	broken   error
	down     error
	config   pgx.ConnConfig
}

func (s *server) Connect(context.Context) (driver.Conn, error) {
	if s.down != nil {
		return nil, s.down
	}
	return conn{s}, nil
}

func (s *server) Driver() driver.Driver { return nil }

func (s *server) record(query string, args []driver.NamedValue) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ran = append(s.ran, query)
	values := make([]any, 0, len(args))
	for _, arg := range args {
		values = append(values, arg.Value)
	}
	s.bound = append(s.bound, values)
	for prefix, err := range s.refuse {
		if strings.HasPrefix(query, prefix) {
			return err
		}
	}
	return nil
}

type conn struct{ s *server }

func (conn) Prepare(string) (driver.Stmt, error) { return nil, errors.ErrUnsupported }

func (conn) Close() error { return nil }

func (conn) Begin() (driver.Tx, error) { return nil, errors.ErrUnsupported }

func (c conn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if err := c.s.record(query, args); err != nil {
		return nil, err
	}
	return driver.RowsAffected(c.s.affected), nil
}

func (c conn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if c.s.slow {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if err := c.s.record(query, args); err != nil {
		return nil, err
	}
	return &rows{columns: c.s.columns, values: c.s.rows, broken: c.s.broken}, nil
}

type rows struct {
	columns []string
	values  [][]driver.Value
	at      int
	broken  error
}

func (r *rows) Columns() []string { return r.columns }

func (r *rows) Close() error { return nil }

func (r *rows) Next(dest []driver.Value) error {
	if r.at == len(r.values) && r.broken != nil {
		return r.broken
	}
	if r.at == len(r.values) {
		return io.EOF
	}
	copy(dest, r.values[r.at])
	r.at++
	return nil
}

func statementTool(access string, statement connections.Statement, input string) connections.Tool {
	return connections.Tool{
		Connection: rigConn, Source: connections.SourcePackage, Access: access, Hash: "sha256:" + access,
		Input: json.RawMessage(input), Output: json.RawMessage(`{"type":"object"}`), Statement: &statement,
	}
}

func findTool() connections.Tool {
	return statementTool("read", connections.Statement{
		SQL: findSQL, Params: []connections.Param{{Name: colStatus, Type: typeText}}, MaxRows: 2, MaxBytes: 1024,
		Timeout: 5000, Columns: map[string]string{"id": typeBigint, colStatus: typeText},
	}, `{"type":"object","required":["status"],"properties":{"status":{"type":"string"}}}`)
}

func closeTool() connections.Tool {
	return statementTool("write", connections.Statement{
		SQL: "UPDATE orders SET status = 'closed' WHERE id = $1", Params: []connections.Param{{Name: "id", Type: typeBigint}},
		MaxRows: 1, MaxBytes: 1024, Timeout: 2000, Columns: map[string]string{},
	}, `{"type":"object","required":["id"],"properties":{"id":{"type":"integer"}}}`)
}

func rigTable() *connections.Table {
	return &connections.Table{Format: connections.Format, Connections: map[string]connections.Connection{
		rigConn: {
			Driver: driverPostgres, Hosts: []string{rigHost}, Postgres: &connections.Postgres{Host: rigHost, Port: 6432},
			Env: []connections.EnvKey{{Setting: settingURL, Key: rigKey}},
		},
		"crm": {Driver: "hubspot"},
	}}
}

func rig(s *server, address string) *Executor {
	table := rigTable()
	tools := &connections.Tools{Tools: map[string]connections.Tool{
		rigConn + "/find-orders": findTool(), rigConn + "/close-order": closeTool(),
	}}
	return &Executor{
		Source: connector.Source{Table: table, Env: func(key string) string {
			if key == rigKey {
				return address
			}
			return ""
		}},
		Tools: tools,
		Open: func(config pgx.ConnConfig) *sql.DB {
			s.config = config
			return sql.OpenDB(s)
		},
	}
}
