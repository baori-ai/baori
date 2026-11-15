//go:build livesmoke

package statements

import (
	"context"
	"os"
	"strconv"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
)

func TestPostgresSmokeRunsOneDeclaredReadStatement(t *testing.T) {
	host := os.Getenv("POSTGRES_SMOKE_HOST")
	port, _ := strconv.Atoi(os.Getenv("POSTGRES_SMOKE_PORT"))
	table := &connections.Table{Format: connections.Format, Connections: map[string]connections.Connection{
		rigConn: {
			Driver: driverPostgres, Hosts: []string{host}, Postgres: &connections.Postgres{Host: host, Port: port},
			Env: []connections.EnvKey{{Setting: settingURL, Key: "POSTGRES_SMOKE_URL"}},
		},
	}}
	e := &Executor{Source: connector.Source{Table: table, Env: os.Getenv}}
	tool := statementTool("read", connections.Statement{
		SQL: "SELECT current_database() AS name", MaxRows: 1, MaxBytes: 4096, Timeout: 5000,
		Columns: map[string]string{"name": "text"},
	}, `{"type":"object","properties":{}}`)
	answer, err := e.Run(context.Background(), tool, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if rows, _ := answer.(map[string]any)["rows"].([]map[string]any); len(rows) != 1 {
		t.Fatalf("the statement answers one row, got %v", answer)
	}
}
