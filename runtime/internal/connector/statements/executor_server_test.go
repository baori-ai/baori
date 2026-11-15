package statements

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
)

const serverTable = "baori_statements_orders"

// serverRig is an executor for the real server the env names, its connection bound to that server's host and port,
// and the server's table holding three rows.
func serverRig(t *testing.T) (*Executor, *pgx.Conn) {
	t.Helper()
	address := conformance.PostgresURL(t)
	parsed, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	port, _ := strconv.Atoi(parsed.Port())
	direct, err := pgx.Connect(context.Background(), address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = direct.Close(context.Background()) })
	for _, line := range []string{
		"CREATE TABLE IF NOT EXISTS " + serverTable + " (id bigint PRIMARY KEY, status text NOT NULL)",
		"TRUNCATE " + serverTable,
		"INSERT INTO " + serverTable + " VALUES (1, 'open'), (2, 'open'), (3, 'closed')",
	} {
		if _, err := direct.Exec(context.Background(), line); err != nil {
			t.Fatal(err)
		}
	}
	table := &connections.Table{Format: connections.Format, Connections: map[string]connections.Connection{
		rigConn: {
			Driver: driverPostgres, Hosts: []string{parsed.Hostname()},
			Postgres: &connections.Postgres{Host: parsed.Hostname(), Port: port},
			Env:      []connections.EnvKey{{Setting: settingURL, Key: rigKey}},
		},
	}}
	env := func(string) string { return address }
	return &Executor{Source: connector.Source{Table: table, Env: env}}, direct
}

func count(t *testing.T, direct *pgx.Conn) int {
	t.Helper()
	var held int
	if err := direct.QueryRow(context.Background(), "SELECT count(*) FROM "+serverTable).Scan(&held); err != nil {
		t.Fatal(err)
	}
	return held
}

func serverTool(access, sql string, params []connections.Param, rows int, bytes int64) connections.Tool {
	properties := []string{}
	for _, param := range params {
		kind := map[string]string{typeText: "string", typeBigint: "integer"}[param.Type]
		properties = append(properties, `"`+param.Name+`":{"type":"`+kind+`"}`)
	}
	return statementTool(access, connections.Statement{
		SQL: sql, Params: params, MaxRows: rows, MaxBytes: bytes, Timeout: 5000,
		Columns: map[string]string{"id": typeBigint, colStatus: typeText},
	}, `{"type":"object","properties":{`+strings.Join(properties, ",")+`}}`)
}

func TestAC42AReadStatementThatInsertsIsRefusedByTheRealDatabaseWith25006(t *testing.T) {
	e, direct := serverRig(t)
	tool := serverTool("read", "INSERT INTO "+serverTable+" (id, status) VALUES ($1, 'sneaked') RETURNING id, status",
		[]connections.Param{{Name: "id", Type: typeBigint}}, 5, 4096)
	_, err := e.Run(context.Background(), tool, map[string]any{"id": float64(9)})
	if !errors.Is(err, ErrMislabelled) {
		t.Fatalf("the database refuses the write inside READ ONLY with 25006, got %v", err)
	}
	if held := count(t, direct); held != 3 {
		t.Fatalf("the row count is unchanged, got %d", held)
	}
}

func TestAC43AnInjectionStringInATextParameterIsStoredAndComparedAsData(t *testing.T) {
	e, direct := serverRig(t)
	injected := "x'); DROP TABLE " + serverTable + "; --"
	text := []connections.Param{{Name: colStatus, Type: typeText}}
	write := serverTool("write", "INSERT INTO "+serverTable+" (id, status) VALUES (4, $1)", text, 1, 1024)
	write.Statement.Columns = map[string]string{}
	if _, err := e.Run(context.Background(), write, map[string]any{colStatus: injected}); err != nil {
		t.Fatal(err)
	}
	read := serverTool("read", "SELECT id, status FROM "+serverTable+" WHERE status = $1", text, 5, 4096)
	answer, err := e.Run(context.Background(), read, map[string]any{colStatus: injected})
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := answer.(map[string]any)["rows"].([]map[string]any)
	if len(rows) != 1 || rows[0][colStatus] != injected || count(t, direct) != 4 {
		t.Fatalf("the value is stored and compared as data and the table stays, got %v", answer)
	}
	if _, err := e.Run(context.Background(), read, map[string]any{colStatus: 7}); err == nil {
		t.Fatal("a value of the wrong type is refused before any query")
	}
}

func TestAC44ARealResultPastItsRowOrByteLimitIsRefusedWhole(t *testing.T) {
	e, _ := serverRig(t)
	all := "SELECT id, status FROM " + serverTable + " ORDER BY id"
	if _, err := e.Run(context.Background(), serverTool("read", all, nil, 3, 4096), map[string]any{}); err != nil {
		t.Fatalf("exactly maxRows rows answer, got %v", err)
	}
	for name, tool := range map[string]connections.Tool{
		"one row more":       serverTool("read", all, nil, 2, 4096),
		"a row wider than B": serverTool("read", "SELECT 1::bigint AS id, repeat('w', 200) AS status", nil, 5, 64),
	} {
		answer, err := e.Run(context.Background(), tool, map[string]any{})
		if answer != nil || err == nil || !strings.Contains(err.Error(), "whole result was refused") {
			t.Fatalf("%s is refused whole, got %v %v", name, answer, err)
		}
	}
}
