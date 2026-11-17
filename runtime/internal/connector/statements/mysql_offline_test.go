package statements

import (
	"context"
	"crypto/x509"
	"database/sql"
	"database/sql/driver"
	"errors"
	"log/slog"
	"net"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	gomysql "github.com/go-sql-driver/mysql"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/engine/grant"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

func TestAC31AC32AMySQLInjectionAttemptIsBoundAsDataAndTheSQLNeverChanges(t *testing.T) {
	s := openRows()
	answer, err := myRig(s, myDSN).Run(context.Background(), myFind(), map[string]any{colStatus: myInject})
	if err != nil || answer.(map[string]any)["rowCount"] != 2 {
		t.Fatalf("a read answers its rows, got %v %v", answer, err)
	}
	want := []string{
		"SET SESSION time_zone = '+00:00'", "SET SESSION max_execution_time = 5000",
		"SET SESSION innodb_lock_wait_timeout = 5", "START TRANSACTION READ ONLY", mySQL, lineBack,
	}
	if !slices.Equal(s.ran, want) || !slices.Equal(s.bound[4], []any{myInject}) {
		t.Fatalf("the injection is sent bound to its ? and the SQL is unchanged, got %v %v", s.ran, s.bound)
	}
}

func TestAC31AMySQLInputOfTheWrongTypeOrAnInterpolatingDSNIsRefusedBeforeAnySend(t *testing.T) {
	refused := openRows()
	_, err := myRig(refused, myDSN).Run(context.Background(), myFind(), map[string]any{colStatus: 7.0})
	if err == nil || len(refused.ran) != 0 {
		t.Fatalf("an input of the wrong type is refused before anything is sent, got %v %v", err, refused.ran)
	}
	_, err = myRig(openRows(), myDSN+"?interpolateParams=true").Run(context.Background(), myFind(),
		map[string]any{colStatus: valueOpen})
	if !errors.Is(err, ErrDSNRefused) || !strings.Contains(err.Error(), "interpolateParams") {
		t.Fatalf("a dsn that asks for interpolated values is refused naming the setting, got %v", err)
	}
}

func TestAC31AC34AllowAllFilesAndMultiStatementsAreSetFalseEvenWhenTheDSNAsks(t *testing.T) {
	s := openRows()
	dsn := myDSN + "?allowAllFiles=true&multiStatements=true&allowCleartextPasswords=true&readTimeout=1s"
	if _, err := myRig(s, dsn).Run(context.Background(), myFind(), map[string]any{colStatus: valueOpen}); err != nil {
		t.Fatal(err)
	}
	if s.mysql.AllowAllFiles || s.mysql.MultiStatements || s.mysql.AllowCleartextPasswords || !s.mysql.ParseTime ||
		s.mysql.Loc != time.UTC || s.mysql.InterpolateParams {
		t.Fatalf("the guard's own settings win over the dsn, got %+v", s.mysql)
	}
}

func TestAC32AMySQLWriteRunsOnlyAsAWriteStepWhichWaitsForItsApproval(t *testing.T) {
	tools := &connections.Tools{Tools: map[string]connections.Tool{myConn + "/close": myTool(plan.AccessWrite, 2000, nil)}}
	step := &plan.Step{ID: "close", Kind: plan.KindTool, Tool: myConn + "/close", Access: "read"}
	if err := grant.ReadPinnedAsWrite(tools, step); !errors.Is(err, grant.ErrToolRefused) {
		t.Fatalf("a mysql write called as a read step, so with no approval, is refused, got %v", err)
	}
	step.Access = plan.AccessWrite
	if err := grant.ReadPinnedAsWrite(tools, step); err != nil {
		t.Fatalf("a mysql write runs as a write step, which the engine holds for its approval, got %v", err)
	}
}

func TestAC35AMySQLResultOneRowPastItsCapIsRefusedWholeAndStopsReading(t *testing.T) {
	held := [][]driver.Value{}
	for id := range 7 {
		held = append(held, []driver.Value{int64(id), []byte(valueOpen)})
	}
	past := &server{columns: []string{"id", colStatus}, rows: held, broken: errors.New("read past the cap")}
	_, err := myRig(past, myDSN).Run(context.Background(), myFind(), map[string]any{colStatus: valueOpen})
	if err == nil || !strings.Contains(err.Error(), "more than its limit of 5 rows") ||
		strings.Contains(err.Error(), "read past") || past.ran[len(past.ran)-1] != lineBack {
		t.Fatalf("the sixth row stops the read, the result is refused whole and rolled back, got %v %v", err, past.ran)
	}
	exact := &server{columns: []string{"id", colStatus}, rows: held[:5]}
	answer, err := myRig(exact, myDSN).Run(context.Background(), myFind(), map[string]any{colStatus: valueOpen})
	if err != nil || answer.(map[string]any)["rowCount"] != 5 {
		t.Fatalf("exactly the cap of 5 rows answers, got %v %v", answer, err)
	}
}

func TestAC36ANextMySQLStatementIsNotHeldToTheEarlierStatementsLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := openRows()
		e := myRig(s, myDSN+"?readTimeout=1s&writeTimeout=1s")
		short := myTool("read", 1000, map[string]string{"id": typeBigint, colStatus: typeText})
		if _, err := e.Run(context.Background(), short, map[string]any{colStatus: valueOpen}); err != nil {
			t.Fatal(err)
		}
		s.slow = true
		tool := myTool("read", 60_000, map[string]string{"id": typeBigint, colStatus: typeText})
		start := time.Now()
		_, err := e.Run(context.Background(), tool, map[string]any{colStatus: valueOpen})
		waited := time.Since(start)
		if waited < 60*time.Second || err == nil || !strings.Contains(err.Error(), "time limit of 60000ms") {
			t.Fatalf("the call waits for its own limit of 60s, got %v and %v", waited, err)
		}
		if s.mysql.ReadTimeout != 0 || s.mysql.WriteTimeout != 0 || s.ran[1] != "SET SESSION max_execution_time = 1000" ||
			s.ran[7] != "SET SESSION max_execution_time = 60000" {
			t.Fatalf("no driver timeout cuts the statement short, got %v %v", s.mysql.ReadTimeout, s.ran)
		}
	})
}

func TestAC36MaxExecutionTimeStopsAReadAndAWriteWaitsForALockNoLongerThanItsLimit(t *testing.T) {
	stopped := &server{refuse: map[string]error{mySelect: &gomysql.MySQLError{Number: mysqlTimedOut, Message: "x"}}}
	_, err := myRig(stopped, myDSN).Run(context.Background(), myFind(), map[string]any{colStatus: valueOpen})
	if err == nil || !strings.Contains(err.Error(), "time limit of 5000ms") {
		t.Fatalf("MAX_EXECUTION_TIME passing is the statement's time limit, got %v", err)
	}
	write := &server{affected: 1}
	tool := myTool("write", 1500, map[string]string{})
	if _, err := myRig(write, myDSN).Run(context.Background(), tool, map[string]any{colStatus: valueOpen}); err != nil {
		t.Fatal(err)
	}
	if write.ran[2] != "SET SESSION innodb_lock_wait_timeout = 2" || write.ran[3] != "START TRANSACTION READ WRITE" ||
		write.ran[len(write.ran)-1] != lineCommit {
		t.Fatalf("a write waits for a lock no longer than its limit and commits, got %v", write.ran)
	}
}

func TestAC39AC34TheMySQLDriverDialsOnlyThroughTheFenceAndVerifiesTLSWhenAsked(t *testing.T) {
	s := openRows()
	e := myRig(s, myDSN+"?tls=true")
	e.Source.Fence = connections.Fence{
		Roots: x509.NewCertPool(), Resolver: vendortest.NewResolver().Answer(rigHost, "127.0.0.1"),
		Dial: func(context.Context, string, string) (net.Conn, error) { near, _ := net.Pipe(); return near, nil },
	}
	if _, err := e.Run(context.Background(), myFind(), map[string]any{colStatus: valueOpen}); err != nil {
		t.Fatal(err)
	}
	if s.mysql.TLS == nil || s.mysql.TLS.InsecureSkipVerify || s.mysql.TLS.RootCAs != e.Source.Fence.Roots ||
		s.mysql.TLS.ServerName != rigHost {
		t.Fatalf("tls=true checks the certificate against the fence's roots, got %+v", s.mysql.TLS)
	}
	made, err := s.mysql.DialFunc(context.Background(), "tcp", rigHost+":3306")
	if err != nil {
		t.Fatalf("the declared host on this machine is reached through the fence, got %v", err)
	}
	_ = made.Close()
	if _, err := s.mysql.DialFunc(context.Background(), "tcp", "other.example:3306"); !errors.Is(err,
		connections.ErrFenced) {
		t.Fatalf("a host outside the declared is refused by the fence, got %v", err)
	}
}

func TestAC39AC34AMySQLDSNThatSkipsTLSChecksOrTheFenceIsRefused(t *testing.T) {
	for _, dsn := range []string{
		myDSN + "?tls=skip-verify", myDSN + "?tls=preferred", "ann:" + myPassword + "@unix(/tmp/m.sock)/shop",
	} {
		_, err := myRig(openRows(), dsn).Run(context.Background(), myFind(), map[string]any{colStatus: valueOpen})
		if !errors.Is(err, ErrDSNRefused) || strings.Contains(err.Error(), myPassword) {
			t.Fatalf("a dsn that skips TLS checks or the fence is refused with no password, got %v", err)
		}
	}
}

type mappedColumn struct {
	name, kind string
	held       driver.Value
	want       any
}

func mappedColumns() []mappedColumn {
	at := time.Date(2026, 1, 15, 11, 30, 0, 5000, time.FixedZone("CEST", 7200))
	return []mappedColumn{
		{"price", kindDecimal, []byte("12345678901234567890.0123456789"), "12345678901234567890.0123456789"},
		{"at", kindDatetime, at, "2026-01-15T09:30:00.000005Z"},
		{"due", kindDate, at, "2026-01-15"},
		{"flags", kindBit, []byte{0x01, 0x02}, uint64(258)},
		{"on", kindBoolean, []byte{0x01}, true},
		{"off", kindBoolean, int64(0), false},
		{"blob", kindBinary, []byte{0x00, 0xff, 0x10}, "AP8Q"},
		{"n", kindInteger, []byte("42"), int64(42)},
		{"wide", typeBigint, int64(9), int64(9)},
		{"ratio", "double", []byte("0.25"), 0.25},
		{"name", typeText, []byte("plain"), "plain"},
		{"doc", kindJSON, []byte(`{"a":[1]}`), nil},
	}
}

func TestAC67DecimalDatetimeBitAndBinaryColumnsMapAsTheReadmeStates(t *testing.T) {
	cases := mappedColumns()
	columns := map[string]string{}
	names, row := []string{}, []driver.Value{}
	for _, one := range cases {
		columns[one.name] = one.kind
		names, row = append(names, one.name), append(row, one.held)
	}
	s := &server{columns: names, rows: [][]driver.Value{row}}
	answer, err := myRig(s, myDSN).Run(context.Background(), myTool("read", 5000, columns),
		map[string]any{colStatus: valueOpen})
	if err != nil {
		t.Fatal(err)
	}
	got := answer.(map[string]any)["rows"].([]map[string]any)[0]
	for _, one := range cases[:len(cases)-1] {
		if got[one.name] != one.want {
			t.Fatalf("%s maps to %v (%T), got %v (%T)", one.name, one.want, one.want, got[one.name], got[one.name])
		}
	}
	if doc, ok := got["doc"].(map[string]any); !ok || len(doc["a"].([]any)) != 1 {
		t.Fatalf("json maps to the value it holds, got %v", got["doc"])
	}
	if (mysqlDialect{}).decode(kindJSON, []byte(myText)) != myText ||
		(mysqlDialect{}).decode("double", []byte("x")) != "x" {
		t.Fatal("a value that cannot be read as its type is answered as its text")
	}
}

func TestAC31MySQLParametersAreBoundAsTheirTypesOrRefusedBeforeAnySend(t *testing.T) {
	d := mysqlDialect{}
	at, _ := d.bound("datetime", "2026-01-15T11:30:00+02:00")
	cases := []struct {
		kind  string
		value any
		want  any
	}{
		{kindInteger, 3.0, int64(3)},
		{"bit", 5.0, uint64(5)},
		{"json", map[string]any{"a": 1}, `{"a":1}`},
		{typeText, nil, nil},
		{kindDecimal, "1.50", "1.50"},
	}
	for _, one := range cases {
		if got, ok := d.bound(one.kind, one.value); !ok || got != one.want {
			t.Fatalf("%s %v binds as %v, got %v", one.kind, one.value, one.want, got)
		}
	}
	if blob, ok := d.bound("binary", "AP8Q"); !ok || string(blob.([]byte)) != "\x00\xff\x10" ||
		at != time.Date(2026, 1, 15, 9, 30, 0, 0, time.UTC) {
		t.Fatalf("binary is decoded from base64 and a datetime is bound in UTC, got %v %v", blob, at)
	}
	tool := myTool("read", 5000, map[string]string{})
	tool.Statement.Params = []connections.Param{{Name: colStatus, Type: "binary"}}
	s := openRows()
	_, err := myRig(s, myDSN).Run(context.Background(), tool, map[string]any{colStatus: "%%not base64"})
	if err == nil || len(s.ran) != 0 {
		t.Fatalf("a binary value that is no base64 is refused before anything is sent, got %v %v", err, s.ran)
	}
}

func TestAC31TheMySQLDSNAndPasswordAreInNoErrorEventOrLogLine(t *testing.T) {
	var logged strings.Builder
	echo := &gomysql.MySQLError{Number: 1045, SQLState: [5]byte{'2', '8', '0', '0', '0'}, Message: myDSN}
	cases := map[string]*server{
		"a driver error that echoes the dsn": {down: errors.New("cannot reach " + myDSN)},
		"a database message with the dsn":    {refuse: map[string]error{mySelect: echo}},
		"a read that writes":                 {refuse: map[string]error{mySelect: &gomysql.MySQLError{Number: 1792}}},
	}
	for name, s := range cases {
		e := myRig(s, myDSN)
		e.Source.Logger = slog.New(slog.NewTextHandler(&logged, nil))
		_, err := e.Run(context.Background(), myFind(), map[string]any{colStatus: valueOpen})
		if err == nil || strings.Contains(err.Error(), myPassword) {
			t.Fatalf("%s: the password is in no error, got %v", name, err)
		}
	}
	_, err := myRig(&server{refuse: map[string]error{mySelect: &gomysql.MySQLError{Number: mysqlReadOnly}}}, myDSN).
		Run(context.Background(), myFind(), map[string]any{colStatus: valueOpen})
	if !errors.Is(err, ErrMislabelled) {
		t.Fatalf("error 1792 names the read statement that writes, got %v", err)
	}
	if strings.Contains(logged.String(), myPassword) || !strings.Contains(logged.String(), "transport=mysql") {
		t.Fatalf("each call is logged with no dsn, got %s", logged.String())
	}
}

func TestAC39AMySQLStatementIsRefusedWithoutItsDSNOrConnection(t *testing.T) {
	open := map[string]any{colStatus: valueOpen}
	if _, err := myRig(openRows(), "").Run(context.Background(), myFind(), open); !errors.Is(err, connector.ErrNoKey) {
		t.Fatalf("a missing dsn is named, got %v", err)
	}
	if _, err := myRig(openRows(), "no dsn at all").Run(context.Background(), myFind(), open); err == nil ||
		!strings.Contains(err.Error(), "cannot read") {
		t.Fatalf("an unreadable dsn is refused, got %v", err)
	}
	e := myRig(openRows(), myDSN)
	other := myFind()
	other.Connection = rigConn
	if e.Handles(other) || e.Expresses(other) == nil {
		t.Fatal("a tool of another connection is not a mysql statement")
	}
	e.Open = func(*gomysql.Config) (*sql.DB, error) { return nil, errors.New("bad " + myDSN) }
	if _, err := e.Run(context.Background(), myFind(), map[string]any{colStatus: valueOpen}); err == nil ||
		strings.Contains(err.Error(), myPassword) {
		t.Fatalf("a dsn the driver refuses is stated with no password, got %v", err)
	}
	if _, err := openMySQL(&gomysql.Config{Net: "tcp", Addr: "x:1", TLSConfig: "unknown"}); err == nil {
		t.Fatal("a config the driver cannot use is refused")
	}
}

func TestAC39AnUnreachableMySQLDatabaseIsStatedThroughTheDefaultDriver(t *testing.T) {
	e := myRig(openRows(), myDSN)
	e.Open = nil
	e.Source.Fence = connections.Fence{
		Resolver: vendortest.NewResolver().Answer(rigHost, "10.0.0.5"),
		Dial:     func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("refused") },
	}
	if _, err := e.Run(context.Background(), myFind(), map[string]any{colStatus: valueOpen}); err == nil ||
		!strings.Contains(err.Error(), "did not answer") {
		t.Fatalf("an unreachable database is stated, got %v", err)
	}
}
