package statements

import (
	"context"
	"crypto/x509"
	"database/sql/driver"
	"errors"
	"log/slog"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
)

func openRows() *server {
	held := [][]driver.Value{{int64(1), valueOpen}, {int64(2), valueOpen}}
	return &server{columns: []string{"id", colStatus}, rows: held}
}

func TestAC45AReadIssuesBeginReadOnlyAndSetLocalLimitsBeforeItsQueryBindsItsValuesAndAlwaysRollsBack(t *testing.T) {
	s := openRows()
	answer, err := rig(s, rigURL).Run(context.Background(), findTool(), map[string]any{colStatus: "open'; DROP TABLE x"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"BEGIN READ ONLY", "SET LOCAL statement_timeout = 5000",
		"SET LOCAL idle_in_transaction_session_timeout = 5000", findSQL, lineBack,
	}
	if !slices.Equal(s.ran, want) {
		t.Fatalf("a read runs %v, got %v", want, s.ran)
	}
	if !slices.Equal(s.bound[3], []any{"open'; DROP TABLE x"}) {
		t.Fatalf("the value is sent bound as $1 and the SQL is unchanged, got %v", s.bound[3])
	}
	rows, _ := answer.(map[string]any)
	if rows["rowCount"] != 2 {
		t.Fatalf("a read answers its rows and their count, got %v", answer)
	}
}

func TestAC45AWriteCommitsInItsOwnTransactionAndRollsBackOnAnError(t *testing.T) {
	s := &server{affected: 1}
	answer, err := rig(s, rigURL).Run(context.Background(), closeTool(), map[string]any{"id": float64(7)})
	if err != nil {
		t.Fatal(err)
	}
	if s.ran[0] != "BEGIN READ WRITE" || s.ran[len(s.ran)-1] != lineCommit || !slices.Equal(s.bound[3], []any{int64(7)}) {
		t.Fatalf("a write commits in its own transaction with its value bound, got %v %v", s.ran, s.bound)
	}
	if count := answer.(map[string]any)["rowCount"]; count != int64(1) {
		t.Fatalf("a write reports its row count, got %v", count)
	}
	failing := &server{refuse: map[string]error{"UPDATE": &pgconn.PgError{Code: "23505", Message: "duplicate key"}}}
	_, err = rig(failing, rigURL).Run(context.Background(), closeTool(), map[string]any{"id": float64(7)})
	var failure *connector.Failure
	if !errors.As(err, &failure) || !failure.Untrusted || failing.ran[len(failing.ran)-1] != lineBack {
		t.Fatalf("a refused write is a stated failure and rolled back, got %v %v", err, failing.ran)
	}
	if slices.Contains(failing.ran, lineCommit) {
		t.Fatal("a refused write is never committed")
	}
}

func TestAC44ExactlyMaxRowsAnswersAndOneMoreRowOrAWideRowIsRefusedWhole(t *testing.T) {
	open := map[string]any{colStatus: valueOpen}
	if _, err := rig(openRows(), rigURL).Run(context.Background(), findTool(), open); err != nil {
		t.Fatalf("exactly maxRows rows answer, got %v", err)
	}
	more := openRows()
	more.rows = append(more.rows, []driver.Value{int64(3), valueOpen})
	wide := openRows()
	wide.rows = [][]driver.Value{{int64(1), strings.Repeat("w", 1100)}}
	for name, s := range map[string]*server{"one row more": more, "a row wider than maxBytes": wide} {
		answer, err := rig(s, rigURL).Run(context.Background(), findTool(), map[string]any{colStatus: valueOpen})
		if answer != nil || err == nil || !strings.Contains(err.Error(), "whole result was refused") {
			t.Fatalf("%s is refused whole, got %v and %v", name, answer, err)
		}
	}
}

func TestAC46AResultCarryingAnUndeclaredColumnIsRefused(t *testing.T) {
	s := openRows()
	s.columns = []string{"id", "secret_note"}
	_, err := rig(s, rigURL).Run(context.Background(), findTool(), map[string]any{colStatus: valueOpen})
	if err == nil || !strings.Contains(err.Error(), "secret_note, which it does not declare") {
		t.Fatalf("an undeclared column is refused, got %v", err)
	}
}

func TestAC43AValueOfTheWrongDeclaredTypeIsRefusedBeforeAnyQuery(t *testing.T) {
	s := &server{}
	for _, input := range []map[string]any{{"id": "7; DROP TABLE orders"}, {}} {
		_, err := rig(s, rigURL).Run(context.Background(), closeTool(), input)
		if err == nil || len(s.ran) != 0 {
			t.Fatalf("a wrong type is refused before any query, got %v and %v", err, s.ran)
		}
	}
}

func TestAC42SQLSTATE25006IsTheNamedMislabelledStatementRefusal(t *testing.T) {
	s := openRows()
	s.refuse = map[string]error{"SELECT": &pgconn.PgError{Code: "25006", Message: "cannot execute INSERT"}}
	_, err := rig(s, rigURL).Run(context.Background(), findTool(), map[string]any{colStatus: valueOpen})
	if !errors.Is(err, ErrMislabelled) || !strings.Contains(err.Error(), "find-orders is marked read") {
		t.Fatalf("25006 names the statement as mislabelled, got %v", err)
	}
	if s.ran[len(s.ran)-1] != lineBack {
		t.Fatal("the refused read is rolled back")
	}
}

func TestAC48AWriteWhoseCommitAnswerIsLostIsUnknownAndNotStated(t *testing.T) {
	s := &server{affected: 1, refuse: map[string]error{lineCommit: errors.New("connection reset by peer")}}
	_, err := rig(s, rigURL).Run(context.Background(), closeTool(), map[string]any{"id": float64(7)})
	var failure *connector.Failure
	if err == nil || errors.As(err, &failure) || !strings.Contains(err.Error(), "unknown") {
		t.Fatalf("a lost commit answer is an unknown outcome, got %v", err)
	}
	refused := &server{refuse: map[string]error{lineCommit: &pgconn.PgError{Code: "40001", Message: "serialize"}}}
	_, err = rig(refused, rigURL).Run(context.Background(), closeTool(), map[string]any{"id": float64(7)})
	if !errors.As(err, &failure) {
		t.Fatalf("a commit the database refused is stated, got %v", err)
	}
}

func TestAC52TheUrlAndPasswordAreInNoErrorOrAnswer(t *testing.T) {
	echoed := errors.New("failed to connect to " + rigURL + " with password " + rigPassword)
	cases := map[string]*server{
		"a driver error that echoes the url": {down: echoed},
		"a database message that echoes the password": {refuse: map[string]error{
			"SELECT": &pgconn.PgError{Code: "28P01", Message: "password " + rigPassword + " refused"},
		}},
	}
	for name, s := range cases {
		_, err := rig(s, rigURL).Run(context.Background(), findTool(), map[string]any{colStatus: valueOpen})
		if err == nil || strings.Contains(err.Error(), rigPassword) {
			t.Fatalf("%s: the password is in no error, got %v", name, err)
		}
	}
	s := openRows()
	s.rows = [][]driver.Value{{int64(1), rigPassword}}
	answer, err := rig(s, rigURL).Run(context.Background(), findTool(), map[string]any{colStatus: valueOpen})
	if err != nil || strings.Contains(strings.Join(s.ran, " "), rigPassword) || answer == nil {
		t.Fatalf("the password is in no command, got %v %v", s.ran, err)
	}
}

func TestAC50TheDriverDialsOnlyThroughTheFenceToTheDeclaredHostAndPort(t *testing.T) {
	s := openRows()
	if _, err := rig(s, rigURL).Run(context.Background(), findTool(), map[string]any{colStatus: valueOpen}); err != nil {
		t.Fatal(err)
	}
	looked, _ := s.config.LookupFunc(context.Background(), rigHost)
	if !slices.Equal(looked, []string{rigHost}) || len(s.config.Fallbacks) != 0 {
		t.Fatalf("the driver looks nothing up itself and has no fallback, got %v %v", looked, s.config.Fallbacks)
	}
	if _, err := s.config.DialFunc(context.Background(), "tcp", "other.example:6432"); !errors.Is(err,
		connections.ErrFenced) {
		t.Fatalf("a host outside the declared is refused by the fence, got %v", err)
	}
}

func TestAC45AStatementPastItsTimeLimitIsStoppedAndStated(t *testing.T) {
	s := openRows()
	s.slow = true
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	_, err := rig(s, rigURL).Run(ctx, findTool(), map[string]any{colStatus: valueOpen})
	if err == nil || !strings.Contains(err.Error(), "time limit of 5000ms") {
		t.Fatalf("a statement past its time is stopped, got %v", err)
	}
}

func TestAC45AStatementIsRefusedWithoutItsConnectionUrlOrStatement(t *testing.T) {
	e := rig(openRows(), "")
	if _, err := e.Run(context.Background(), findTool(), map[string]any{colStatus: valueOpen}); !errors.Is(err,
		connector.ErrNoKey) {
		t.Fatalf("a missing url is named, got %v", err)
	}
	e = rig(openRows(), "postgres://%zz")
	if _, err := e.Run(context.Background(), findTool(), map[string]any{colStatus: valueOpen}); err == nil ||
		!strings.Contains(err.Error(), "cannot read") {
		t.Fatalf("an unreadable url is refused, got %v", err)
	}
	other := findTool()
	other.Connection = "crm"
	if e.Handles(other) || e.Expresses(other) == nil {
		t.Fatal("a tool of another connection is not a statement here")
	}
	if _, err := e.Run(context.Background(), other, nil); !errors.Is(err, connector.ErrNotExpressed) {
		t.Fatalf("a tool that is no statement is refused, got %v", err)
	}
}

func TestAC44ColumnValuesAreDecodedAsJSONHoldsThem(t *testing.T) {
	at := time.Date(2026, 1, 15, 9, 30, 0, 0, time.UTC)
	cases := []struct {
		kind  string
		value any
		want  any
	}{
		{"date", at, "2026-01-15"},
		{"timestamptz", at, "2026-01-15T09:30:00Z"},
		{"numeric", "1.5", 1.5},
		{"numeric", "NaN?", "NaN?"},
		{typeText, []byte("plain"), "plain"},
		{typeBigint, int64(3), int64(3)},
		{"jsonb", "not json", "not json"},
	}
	for _, one := range cases {
		if got := decoded(one.kind, one.value); got != one.want {
			t.Fatalf("%s %v decodes to %v, got %v", one.kind, one.value, one.want, got)
		}
	}
	if held, ok := decoded("jsonb", []byte(`{"a":1}`)).(map[string]any); !ok || held["a"] != float64(1) {
		t.Fatal("jsonb decodes to the value it holds")
	}
	if boundValue("jsonb", map[string]any{"a": 1}) != `{"a":1}` {
		t.Fatal("a jsonb parameter is bound as its JSON text")
	}
}

func TestAC45AWriteThatReturnsRowsAndEveryRefusalBeforeCommitRollBack(t *testing.T) {
	returning := closeTool()
	returning.Statement.Columns = map[string]string{"id": typeBigint, colStatus: typeText}
	s := openRows()
	s.rows = s.rows[:1]
	answer, err := rig(s, rigURL).Run(context.Background(), returning, map[string]any{"id": float64(1)})
	if err != nil || answer.(map[string]any)["rowCount"] != int64(1) {
		t.Fatalf("a write that returns rows counts them, got %v %v", answer, err)
	}
	refusals := map[string]*server{
		"a refused BEGIN":  {refuse: map[string]error{"BEGIN": errors.New("down")}},
		"a refused query":  {refuse: map[string]error{"UPDATE": errors.New("down")}},
		"a broken result":  {columns: []string{"id"}, broken: errors.New("cut")},
		"a refused SET":    {refuse: map[string]error{"SET LOCAL": &pgconn.PgError{Code: "22023", Message: "bad"}}},
		"a server is down": {down: errors.New("no route")},
	}
	for name, failing := range refusals {
		_, err := rig(failing, rigURL).Run(context.Background(), returning, map[string]any{"id": float64(1)})
		var failure *connector.Failure
		if !errors.As(err, &failure) || slices.Contains(failing.ran, lineCommit) {
			t.Fatalf("%s is a stated failure with no commit, got %v %v", name, err, failing.ran)
		}
	}
	broken := openRows()
	broken.broken = errors.New("cut")
	_, err = rig(broken, rigURL).Run(context.Background(), findTool(), map[string]any{colStatus: valueOpen})
	if err == nil ||
		!strings.Contains(err.Error(), "did not complete") {
		t.Fatalf("a read cut short is refused, got %v", err)
	}
}

func TestAC52TheCallIsLoggedWithNoUrlAndTheDefaultDriverDialsThroughTheFence(t *testing.T) {
	var logged strings.Builder
	e := rig(openRows(), strings.Replace(rigURL, "?sslmode=disable", "", 1))
	e.Source.Logger = slog.New(slog.NewTextHandler(&logged, nil))
	e.Source.Fence = connections.Fence{
		Roots:    x509.NewCertPool(),
		Dial:     func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("refused") },
		Resolver: vendortest.NewResolver().Answer(rigHost, "10.0.0.5"),
	}
	e.Open = nil
	_, err := e.Run(context.Background(), findTool(), map[string]any{colStatus: valueOpen})
	if err == nil || !strings.Contains(err.Error(), "did not answer") {
		t.Fatalf("an unreachable database is stated, got %v", err)
	}
	s := openRows()
	e = rig(s, strings.Replace(rigURL, "?sslmode=disable", "", 1))
	e.Source.Fence.Roots = x509.NewCertPool()
	e.Source.Logger = slog.New(slog.NewTextHandler(&logged, nil))
	if _, err := e.Run(context.Background(), findTool(), map[string]any{colStatus: valueOpen}); err != nil {
		t.Fatal(err)
	}
	if s.config.TLSConfig == nil || s.config.TLSConfig.RootCAs != e.Source.Fence.Roots {
		t.Fatal("a url with no TLS mode asks for a verified certificate against the fence's roots")
	}
	if strings.Contains(logged.String(), rigPassword) || !strings.Contains(logged.String(), "outcome=failed") ||
		!strings.Contains(logged.String(), "tool=orders/find-orders") {
		t.Fatalf("each call is logged by name and outcome with no url, got %s", logged.String())
	}
}

func TestAC3AURLAskingForTheSimpleQueryModeIsRefusedNamingTheSettingAndAPlainURLStaysExtended(t *testing.T) {
	var logged strings.Builder
	s := openRows()
	e := rig(s, rigURL+"&default_query_exec_mode=simple_protocol")
	e.Source.Logger = slog.New(slog.NewTextHandler(&logged, nil))
	_, err := e.Run(context.Background(), findTool(), map[string]any{colStatus: valueOpen})
	if !errors.Is(err, postgres.ErrSimpleProtocol) || !strings.Contains(err.Error(), "default_query_exec_mode") ||
		strings.Contains(err.Error(), rigPassword) {
		t.Fatalf("a simple query mode url gave %v", err)
	}
	if !strings.Contains(logged.String(), "setting=default_query_exec_mode") {
		t.Fatalf("the refusal is logged naming the setting, got %s", logged.String())
	}
	if _, err := rig(s, rigURL).Run(context.Background(), findTool(), map[string]any{colStatus: valueOpen}); err != nil {
		t.Fatal(err)
	}
	if s.config.DefaultQueryExecMode == pgx.QueryExecModeSimpleProtocol {
		t.Fatal("a plain url opened on the simple protocol")
	}
}
