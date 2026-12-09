package egretsettings

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
)

const (
	beginText   = "BEGIN"
	commitText  = "COMMIT"
	refusedText = "refused"
)

var errRefused = errors.New(refusedText)

// failing gives a server from made that refuses the first command holding match, or answers it with rows when given.
func failing(made func() *server, match string, rows ...[]driver.Value) *server {
	s := made()
	first := rule{match: match, rows: rows, err: errRefused}
	if rows != nil {
		first.err = nil
	}
	s.rules = append([]rule{first}, s.rules...)
	return s
}

// failed reports whether any check failed.
func failed(checks ...bool) bool { return slices.Contains(checks, true) }

// rule answers every command that holds its text: with an error, or, for a query, with its rows. The first rule that
// matches wins, so a test puts the narrow text first.
type rule struct {
	match string
	rows  [][]driver.Value
	err   error
}

// server is the settings database held in memory behind the database/sql driver boundary: it records every command,
// transaction step and bound value, answers by its rules, and may be down or break its rows part way.
type server struct {
	mu     sync.Mutex
	ran    []string
	bound  [][]any
	rules  []rule
	down   error
	broken error
}

func (s *server) Connect(context.Context) (driver.Conn, error) {
	if s.down != nil {
		return nil, s.down
	}
	return conn{s}, nil
}

func (s *server) Driver() driver.Driver { return nil }

// answer records a command with its values and gives the first matching rule.
func (s *server) answer(query string, args []driver.NamedValue) rule {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ran = append(s.ran, query)
	values := make([]any, 0, len(args))
	for _, arg := range args {
		values = append(values, arg.Value)
	}
	s.bound = append(s.bound, values)
	for _, r := range s.rules {
		if strings.Contains(query, r.match) {
			return r
		}
	}
	return rule{}
}

// commands gives every command run so far that holds the text.
func (s *server) commands(text string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var found []string
	for _, query := range s.ran {
		if strings.Contains(query, text) {
			found = append(found, query)
		}
	}
	return found
}

// valuesOf gives the values bound to the last command that holds the text.
func (s *server) valuesOf(text string) []any {
	s.mu.Lock()
	defer s.mu.Unlock()
	for at := len(s.ran) - 1; at >= 0; at-- {
		if strings.Contains(s.ran[at], text) {
			return s.bound[at]
		}
	}
	return nil
}

func (s *server) open() *DB { return &DB{db: sql.OpenDB(s)} }

type conn struct{ s *server }

func (conn) Prepare(string) (driver.Stmt, error) { return nil, errors.ErrUnsupported }

func (conn) Close() error { return nil }

func (conn) Begin() (driver.Tx, error) { return nil, errors.ErrUnsupported }

func (c conn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	if r := c.s.answer(beginText, nil); r.err != nil {
		return nil, r.err
	}
	return tx(c), nil
}

func (c conn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if r := c.s.answer(query, args); r.err != nil {
		return nil, r.err
	}
	return driver.RowsAffected(1), nil
}

func (c conn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	r := c.s.answer(query, args)
	if r.err != nil {
		return nil, r.err
	}
	width := 1
	if len(r.rows) > 0 {
		width = len(r.rows[0])
	}
	return &rows{width: width, values: r.rows, broken: c.s.broken}, nil
}

type tx struct{ s *server }

func (t tx) Commit() error { return t.s.answer(commitText, nil).err }

func (t tx) Rollback() error { return t.s.answer("ROLLBACK", nil).err }

type rows struct {
	width  int
	values [][]driver.Value
	at     int
	broken error
}

func (r *rows) Columns() []string {
	names := make([]string, r.width)
	for i := range names {
		names[i] = fmt.Sprint("c", i)
	}
	return names
}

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
