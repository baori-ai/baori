package dataapi

import (
	"context"
	"database/sql/driver"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const (
	testRegion  = "eu-west-1"
	testCluster = "arn:cluster"
	testSecret  = "arn:secret"
	testDB      = "runs"
)

func fakeTransport(t *testing.T, api *fakeAPI) *transport {
	t.Helper()
	server := httptest.NewServer(api.handler())
	t.Cleanup(server.Close)
	return &transport{cfg: Config{
		Endpoint: server.URL, Region: testRegion, ResourceARN: testCluster, SecretARN: testSecret,
		Database: testDB, Clock: &fakeClock{now: time.Unix(1, 0)}, Client: server.Client(),
		Env: func(string) string { return "" },
	}}
}

func TestAC6TheConnectorDriverOpensNothingFromAURL(t *testing.T) {
	connector := NewConnector(Config{})
	if _, err := connector.Driver().Open("ignored"); !errors.Is(err, errNoDSN) {
		t.Fatalf("Open from a url gave %v", err)
	}
}

func TestAC2PrepareAndLastInsertIdAreNotSupportedByName(t *testing.T) {
	c := &conn{}
	if _, err := c.Prepare("SELECT 1"); !errors.Is(err, errNoPrepare) {
		t.Fatalf("Prepare gave %v", err)
	}
	if _, err := (result{}).LastInsertId(); !errors.Is(err, errNoLastID) {
		t.Fatalf("LastInsertId gave %v", err)
	}
}

func TestAC2ConnBeginOpensATransactionThroughTheTransport(t *testing.T) {
	c := &conn{transport: fakeTransport(t, &fakeAPI{})}
	tx, err := c.Begin()
	if err != nil || c.tx != "tx-1" {
		t.Fatalf("Begin gave %v, id %q", err, c.tx)
	}
	if err := tx.Commit(); err != nil || c.tx != "" {
		t.Fatalf("Commit gave %v, id %q", err, c.tx)
	}
}

func TestAC2AValueOfAnUnsupportedTypeIsRefusedThroughEveryPath(t *testing.T) {
	if _, err := toField([]string{"not", "a", "value"}); err == nil {
		t.Fatal("an unsupported type was accepted")
	}
	bad := []driver.NamedValue{{Ordinal: 1, Value: []string{"x"}}}
	tr := fakeTransport(t, &fakeAPI{})
	if _, err := tr.execute(context.Background(), "", `INSERT INTO runs VALUES ($1)`, bad); err == nil {
		t.Fatal("execute accepted an unsupported value")
	}
	if _, err := tr.batch(context.Background(), `INSERT INTO runs VALUES ($1)`, [][]driver.NamedValue{bad}); err == nil {
		t.Fatal("batch accepted an unsupported value")
	}
}

func TestAC2ATimeRidesAsTextAndNullReadsBackAsNil(t *testing.T) {
	at := time.Date(2026, 11, 19, 8, 30, 0, 0, time.UTC)
	got, err := toField(at)
	if err != nil || got.StringValue == nil || !strings.HasPrefix(*got.StringValue, "2026-11-19 08:30:00") {
		t.Fatalf("a time rode as %+v (%v)", got, err)
	}
	if fromField(field{}) != nil {
		t.Fatal("an empty field did not read back as nil")
	}
	yes := true
	if fromField(field{IsNull: &yes}) != nil {
		t.Fatal("an explicit null did not read back as nil")
	}
}

func TestAC3CodeOfIsUnknownWhenTheBodyNamesNoType(t *testing.T) {
	for _, data := range []string{`not json`, `{}`, `{"__type":""}`} {
		if got := codeOf("", []byte(data)); got != unknownCode {
			t.Fatalf("%q read as %q", data, got)
		}
	}
	if got := codeOf("", []byte(`{"__type":"svc#DatabaseResumingException"}`)); got != resumeType {
		t.Fatalf("a namespaced type read as %q", got)
	}
}

func TestAC2RowsReadToEOFAcrossAShortRow(t *testing.T) {
	r := newRows(executeResult{
		ColumnMetadata: []columnMeta{{Name: "a"}, {Name: "b"}},
		Records:        [][]field{{}},
	})
	if cols := r.Columns(); len(cols) != 2 {
		t.Fatalf("columns were %v", cols)
	}
	dest := make([]driver.Value, 2)
	if err := r.Next(dest); err != nil {
		t.Fatalf("the first row gave %v", err)
	}
	if r.Next(dest) == nil {
		t.Fatal("a second Next did not report the end of the rows")
	}
	_ = r.Close()
}
