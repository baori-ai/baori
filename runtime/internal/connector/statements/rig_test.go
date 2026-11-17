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

	gomysql "github.com/go-sql-driver/mysql"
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
	mysql    *gomysql.Config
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

const (
	myConn      = "sales"
	myKey       = "SALES_MYSQL_DSN"
	myPassword  = "canary-pass-9"
	myDSN       = "ann:" + myPassword + "@tcp(" + rigHost + ":3306)/shop"
	mySQL       = "SELECT id, status FROM orders WHERE status = ?"
	myInject    = "x' OR 1=1; DROP TABLE orders; -- "
	mySelect    = "SELECT id"
	driverMySQL = "mysql"
	kindDecimal = "decimal"
	myText      = "a text"
)

func myTool(access string, timeout int64, columns map[string]string) connections.Tool {
	tool := statementTool(access, connections.Statement{
		Dialect: driverMySQL, SQL: mySQL, Params: []connections.Param{{Name: colStatus, Type: typeText}},
		MaxRows: 5, MaxBytes: 4096, Timeout: timeout, Columns: columns,
	}, `{"type":"object","required":["status"],"properties":{"status":{"type":"string"}}}`)
	tool.Connection = myConn
	return tool
}

func myFind() connections.Tool {
	return myTool("read", 5000, map[string]string{"id": typeBigint, colStatus: typeText})
}

func myRig(s *server, dsn string) *MySQL {
	table := &connections.Table{Format: connections.Format, Connections: map[string]connections.Connection{
		myConn: {
			Driver: driverMySQL, Hosts: []string{rigHost}, MySQL: &connections.MySQL{Host: rigHost, Port: 3306},
			Env: []connections.EnvKey{{Setting: settingDSN, Key: myKey}},
		},
	}}
	env := func(key string) string {
		if key == myKey {
			return dsn
		}
		return ""
	}
	return &MySQL{Source: connector.Source{Table: table, Env: env}, Open: func(config *gomysql.Config) (*sql.DB, error) {
		s.mysql = config
		return sql.OpenDB(s), nil
	}}
}
