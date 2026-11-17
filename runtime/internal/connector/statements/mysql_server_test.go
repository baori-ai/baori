package statements

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"

	gomysql "github.com/go-sql-driver/mysql"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
)

// mysqlEnv names the MySQL server the real-server proofs run against; the connector-mysql CI job sets it.
const mysqlEnv = "MYSQL_TEST_DSN"

const myTable = "baori_statements_sales"

// mysqlServer is an executor for the real server the env names, its connection bound to that server's host and port,
// and the server's table holding two rows with a column of each mapped type. With no server named the proof reports
// skipped, never passed.
func mysqlServer(t *testing.T) (*MySQL, *sql.DB) {
	t.Helper()
	dsn := os.Getenv(mysqlEnv)
	conformance.SkipUnless(t, dsn != "", "set "+mysqlEnv+" to a MySQL server dsn to run the real MySQL proofs")
	config, err := gomysql.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	host, port, _ := net.SplitHostPort(config.Addr)
	number, _ := strconv.Atoi(port)
	direct, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = direct.Close() })
	for _, line := range []string{
		"DROP TABLE IF EXISTS " + myTable,
		"CREATE TABLE " + myTable + " (id BIGINT PRIMARY KEY, status VARCHAR(64) NOT NULL, price DECIMAL(30,10), " +
			"at DATETIME(6), flags BIT(10), paid BIT(1), blob_data VARBINARY(16), doc JSON)",
		"INSERT INTO " + myTable + " VALUES (1, 'open', 12345678901234567890.0123456789, '2026-01-15 09:30:00.5', " +
			"b'1000000010', b'1', X'00FF10', '{\"a\":[1]}'), (2, 'closed', 0, NULL, b'0', b'0', NULL, NULL)",
	} {
		if _, err := direct.ExecContext(context.Background(), line); err != nil {
			t.Fatal(err)
		}
	}
	table := &connections.Table{Format: connections.Format, Connections: map[string]connections.Connection{
		myConn: {
			Driver: driverMySQL, Hosts: []string{host}, MySQL: &connections.MySQL{Host: host, Port: number},
			Env: []connections.EnvKey{{Setting: settingDSN, Key: myKey}},
		},
	}}
	return &MySQL{Source: connector.Source{Table: table, Env: func(string) string { return dsn }}}, direct
}

func serverStatement(access, sql string, params []connections.Param, columns map[string]string) connections.Tool {
	tool := statementTool(access, connections.Statement{
		Dialect: driverMySQL, SQL: sql, Params: params, MaxRows: 5, MaxBytes: 8192, Timeout: 60_000, Columns: columns,
	}, `{"type":"object","properties":{"status":{"type":"string"},"id":{"type":"integer"}}}`)
	tool.Connection = myConn
	return tool
}

func TestAC38AC31AnInjectionIntoARealMySQLIsStoredAndComparedAsData(t *testing.T) {
	e, direct := mysqlServer(t)
	params := []connections.Param{{Name: "id", Type: typeBigint}, {Name: colStatus, Type: typeText}}
	insert := serverStatement("write", "INSERT INTO "+myTable+" (id, status) VALUES (?, ?)", params, nil)
	if _, err := e.Run(context.Background(), insert, map[string]any{"id": 9.0, colStatus: myInject}); err != nil {
		t.Fatal(err)
	}
	find := serverStatement("read", "SELECT id FROM "+myTable+" WHERE status = ?", params[1:],
		map[string]string{"id": typeBigint})
	answer, err := e.Run(context.Background(), find, map[string]any{colStatus: myInject})
	if err != nil || answer.(map[string]any)["rowCount"] != 1 {
		t.Fatalf("the injection is stored and found as data, got %v %v", answer, err)
	}
	var count int
	if err := direct.QueryRowContext(context.Background(), "SELECT count(*) FROM "+myTable).Scan(&count); err != nil ||
		count != 3 {
		t.Fatalf("the table is still there with its three rows, got %d %v", count, err)
	}
}

func TestAC38AC37AStatementWhoseMarksDoNotMatchItsParametersIsRefusedBeforeItRuns(t *testing.T) {
	e, _ := mysqlServer(t)
	params := []connections.Param{{Name: colStatus, Type: typeText}}
	tool := serverStatement("read", "SELECT id FROM "+myTable+" WHERE status = ? AND id = ?", params,
		map[string]string{"id": typeBigint})
	if _, err := e.Run(context.Background(), tool, map[string]any{colStatus: valueOpen}); err == nil {
		t.Fatal("two ? with one parameter is refused before the statement runs")
	}
}

func TestAC38AC67ARealMySQLResultMapsDecimalDatetimeBitAndBinaryAsStated(t *testing.T) {
	e, _ := mysqlServer(t)
	columns := map[string]string{
		"price": kindDecimal, "at": kindDatetime, "flags": kindBit, "paid": kindBoolean, "blob_data": kindBinary,
		"doc": kindJSON,
	}
	tool := serverStatement("read", "SELECT price, at, flags, paid, blob_data, doc FROM "+myTable+" WHERE id = ?",
		[]connections.Param{{Name: "id", Type: typeBigint}}, columns)
	answer, err := e.Run(context.Background(), tool, map[string]any{"id": 1.0})
	if err != nil {
		t.Fatal(err)
	}
	row := answer.(map[string]any)["rows"].([]map[string]any)[0]
	if row["price"] != "12345678901234567890.0123456789" || row["at"] != "2026-01-15T09:30:00.5Z" ||
		row["flags"] != uint64(514) || row["paid"] != true || row["blob_data"] != "AP8Q" {
		t.Fatalf("each column maps as the README states, got %v", row)
	}
}

func TestAC38AC36ARealMySQLReadRunsUnderItsOwnLimitAndAReadThatWritesIsMislabelled(t *testing.T) {
	e, direct := mysqlServer(t)
	_, err := direct.ExecContext(context.Background(), "SET GLOBAL max_execution_time = 1000")
	conformance.SkipUnless(t, err == nil, "the server's user cannot set a global limit lower than the statement's")
	t.Cleanup(func() { _, _ = direct.ExecContext(context.Background(), "SET GLOBAL max_execution_time = 0") })
	limit := serverStatement("read", "SELECT @@session.max_execution_time AS held", nil,
		map[string]string{"held": typeBigint})
	earlier := limit
	earlier.Statement = &connections.Statement{
		Dialect: driverMySQL, SQL: limit.Statement.SQL, MaxRows: 5, MaxBytes: 8192, Timeout: 500,
		Columns: limit.Statement.Columns,
	}
	if _, err := e.Run(context.Background(), earlier, map[string]any{}); err != nil {
		t.Fatal(err)
	}
	answer, err := e.Run(context.Background(), limit, map[string]any{})
	if err != nil || fmt.Sprint(answer.(map[string]any)["rows"].([]map[string]any)[0]["held"]) != "60000" {
		t.Fatalf("a read runs under its own limit of 60000ms, got %v %v", answer, err)
	}
	sneak := serverStatement("read", "INSERT INTO "+myTable+" (id, status) VALUES (?, 'sneaked')",
		[]connections.Param{{Name: "id", Type: typeBigint}}, nil)
	if _, err := e.Run(context.Background(), sneak, map[string]any{"id": 8.0}); !errors.Is(err, ErrMislabelled) ||
		strings.Contains(err.Error(), os.Getenv(mysqlEnv)) {
		t.Fatalf("a read that writes is refused by the server and named, got %v", err)
	}
}

func TestAC38AC34ALoadDataLocalFileIsRefusedAndNoRowIsAdded(t *testing.T) {
	e, direct := mysqlServer(t)
	if _, err := direct.ExecContext(context.Background(), "SET GLOBAL local_infile = 1"); err == nil {
		t.Cleanup(func() { _, _ = direct.ExecContext(context.Background(), "SET GLOBAL local_infile = 0") })
	}
	file := t.TempDir() + "/rows.csv"
	if err := os.WriteFile(file, []byte("7,planted\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	load := serverStatement("write", "LOAD DATA LOCAL INFILE '"+file+"' INTO TABLE "+myTable+
		" FIELDS TERMINATED BY ',' (id, status)", nil, nil)
	if _, err := e.Run(context.Background(), load, map[string]any{}); err == nil {
		t.Fatal("a LOAD DATA LOCAL statement is refused, so no file on this machine is sent")
	}
	var count int
	if err := direct.QueryRowContext(context.Background(), "SELECT count(*) FROM "+myTable).Scan(&count); err != nil ||
		count != 2 {
		t.Fatalf("no row of the file is added, got %d %v", count, err)
	}
}
