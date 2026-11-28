package dataapi

import (
	"bytes"
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

// step is one scripted client outcome: an error, or an answer with a status and an error code.
type step struct {
	err    error
	status int
	code   string
}

// scriptedClient plays its steps in order, repeating the last, and counts the sends.
type scriptedClient struct {
	steps []step
	calls int
}

func (s *scriptedClient) RoundTrip(*http.Request) (*http.Response, error) {
	at := min(s.calls, len(s.steps)-1)
	s.calls++
	one := s.steps[at]
	if one.err != nil {
		return nil, one.err
	}
	header := http.Header{}
	if one.code != "" {
		header.Set(headerErrorType, one.code)
	}
	return &http.Response{StatusCode: one.status, Header: header, Body: io.NopCloser(bytes.NewReader([]byte(`{}`)))}, nil
}

func scripted(t *testing.T, steps ...step) (*sql.DB, *scriptedClient, *fakeClock) {
	t.Helper()
	client := &scriptedClient{steps: steps}
	clock := &fakeClock{now: time.Unix(1700000000, 0)}
	db := sql.OpenDB(NewConnector(Config{
		Endpoint: "https://data.example.invalid", Region: testRegion, ResourceARN: testCluster, SecretARN: testSecret,
		Database: testDB, Clock: clock, Client: &http.Client{Transport: client},
		Env: func(key string) string {
			return map[string]string{keyAccess: fakeKeyID, keySecret: "shhh-secret", keyToken: "tok-secret"}[key]
		},
	}))
	t.Cleanup(func() { _ = db.Close() })
	return db, client, clock
}

const fakeKeyID = "AKID"

// wireError is what the HTTP client gives for a failed send, with the URL it adds.
func wireError(op string, errno error) error {
	return &url.Error{Op: "Post", URL: "https://data.example.invalid/Execute", Err: &net.OpError{
		Op: op, Net: "tcp", Err: os.NewSyscallError(op, errno),
	}}
}

const (
	readSQL  = `SELECT id FROM runs WHERE id = $1`
	writeSQL = `UPDATE runs SET id = $1`
)

// runQuery sends a read or a write the way its text says.
func runQuery(db *sql.DB, query string) error {
	if !strings.HasPrefix(query, "SELECT") {
		_, err := db.ExecContext(context.Background(), query, "r1")
		return err
	}
	rows, err := db.QueryContext(context.Background(), query, "r1")
	if err == nil {
		_ = rows.Close()
	}
	return err
}

// @obligation AC-22
func TestAC22RetriesOnlyUnsentOrReadCallsWithCause(t *testing.T) {
	dialRefused, ok := wireError("dial", syscall.ECONNREFUSED), step{status: 200}
	replyReset := wireError("read", syscall.ECONNRESET)
	cases := []struct {
		name  string
		steps []step
		query string
		calls int
		fails bool
	}{
		{"a write refused at dial is retried", []step{{err: dialRefused}, ok}, writeSQL, 2, false},
		{"a read whose reply was reset is retried", []step{{err: replyReset}, ok}, readSQL, 2, false},
		{"a read answered 503 is retried", []step{{status: 503, code: unavailableType}, ok}, readSQL, 2, false},
		{"a read answered 504 is retried", []step{{status: 504, code: dbDownType}, ok}, readSQL, 2, false},
		{"a write answered 503 is not retried", []step{{status: 503, code: unavailableType}, ok}, writeSQL, 1, true},
		{"a write whose reply was reset is not retried", []step{{err: replyReset}, ok}, writeSQL, 1, true},
		{
			"a read answered 500 is not retried",
			[]step{{status: 500, code: "InternalServerErrorException"}, ok},
			readSQL, 1, true,
		},
		{
			"a write answered a statement timeout is not retried",
			[]step{{status: 400, code: "StatementTimeoutException"}, ok},
			writeSQL, 1, true,
		},
		{"a read that keeps failing stops at three tries", []step{{err: dialRefused}}, readSQL, 3, true},
		{"a write refused at dial stops at three tries", []step{{err: dialRefused}}, writeSQL, 3, true},
	}
	for _, c := range cases {
		db, client, clock := scripted(t, c.steps...)
		err := runQuery(db, c.query)
		var total time.Duration
		for _, d := range clock.slept {
			total += d
		}
		if client.calls != c.calls || (err != nil) != c.fails || total >= retryWindow {
			t.Errorf("%s: %d sends (want %d), error %v, waited %v", c.name, client.calls, c.calls, err, total)
		}
	}
}

// @obligation AC-22
func TestAC22BeginTransactionRetriesOn503(t *testing.T) {
	db, client, _ := scripted(t, step{status: 503, code: unavailableType}, step{status: 200})
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil || client.calls != 2 {
		t.Fatalf("begin gave %v after %d sends", err, client.calls)
	}
	_ = tx
}

// @obligation AC-23
func TestAC23AWriteSentOnceIsNeverResent(t *testing.T) {
	replyReset, ok := wireError("read", syscall.ECONNRESET), step{status: 200}
	db, client, _ := scripted(t, step{err: replyReset}, ok)
	_, err := db.ExecContext(context.Background(), writeSQL, "r1")
	if client.calls != 1 || !errors.Is(err, ErrUnreachable) || !errors.Is(err, syscall.ECONNRESET) {
		t.Fatalf("a lost write reply gave %d sends and %v", client.calls, err)
	}
	if !errors.Is(err, ErrOutcomeUnknown) {
		t.Fatalf("a lost write reply was not reported as unknown: %v", err)
	}
}

// @obligation AC-23
func TestAC23ALostCommitReplyIsReportedAsOutcomeUnknown(t *testing.T) {
	replyReset, ok := wireError("read", syscall.ECONNRESET), step{status: 200}
	db, client, _ := scripted(t, step{status: 200}, step{err: replyReset}, ok)
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	err = tx.Commit()
	if client.calls != 2 || !errors.Is(err, ErrOutcomeUnknown) || !strings.Contains(err.Error(), "outcome unknown") {
		t.Fatalf("a lost commit reply gave %d sends and %v", client.calls, err)
	}
}

// @obligation AC-24
func TestAC24ErrorWrapsCauseBesideUnreachable(t *testing.T) {
	db, _, _ := scripted(t, step{err: wireError("dial", syscall.ECONNREFUSED)})
	_, err := db.ExecContext(context.Background(), writeSQL, "secret-value-7")
	var op *net.OpError
	if !errors.Is(err, ErrUnreachable) || !errors.Is(err, syscall.ECONNREFUSED) || !errors.As(err, &op) {
		t.Fatalf("the error lost its cause: %v", err)
	}
	leaks := []string{"data.example.invalid", fakeKeyID, "shhh-secret", "tok-secret", "secret-value-7", "Authorization"}
	for _, leak := range leaks {
		if strings.Contains(err.Error(), leak) {
			t.Fatalf("the error shows %q: %v", leak, err)
		}
	}
	if !strings.Contains(err.Error(), "connection refused") {
		t.Fatalf("the error does not name the kind: %v", err)
	}
}

// @obligation AC-25
func TestAC25ResumeBudgetAndRetryCapAreSeparate(t *testing.T) {
	resuming := step{status: 400, code: resumeType}
	db, client, clock := scripted(t, resuming)
	_, err := db.ExecContext(context.Background(), writeSQL, "r1")
	var waited time.Duration
	for _, d := range clock.slept {
		waited += d
	}
	if !errors.Is(err, ErrResuming) || waited < DefaultResumeBudget || client.calls <= maxTries {
		t.Fatalf("resume was cut: %v after %v and %d sends", err, waited, client.calls)
	}
	db, client, clock = scripted(t, step{status: 503, code: unavailableType})
	rows, err := db.QueryContext(context.Background(), readSQL, "r1")
	if err == nil {
		_ = rows.Close()
		t.Fatal("a 503 that never ends gave no error")
	}
	waited = 0
	for _, d := range clock.slept {
		waited += d
	}
	if client.calls != maxTries || waited >= retryWindow {
		t.Fatalf("503 retries gave %d sends over %v", client.calls, waited)
	}
}

func TestIsReadSeparatesReadsFromWrites(t *testing.T) {
	for query, want := range map[string]bool{
		"select 1": true, "SELECT nextval('s')": false, "SELECT a INTO b FROM c": false, "INSERT INTO t VALUES (1)": false,
		"": false, "WITH x AS (DELETE FROM t RETURNING 1) SELECT 1 FROM x": false,
	} {
		if isRead(query) != want {
			t.Errorf("isRead(%q) = %v", query, !want)
		}
	}
}

func TestFailureKindNamesEachCauseInPlainWords(t *testing.T) {
	for want, err := range map[string]error{
		"canceled":           context.Canceled,
		"name lookup failed": &net.DNSError{Name: "x"},
		"connection reset":   syscall.ECONNRESET,
		"TLS failure":        &tls.CertificateVerificationError{},
		"timed out":          context.DeadlineExceeded,
		"connection closed":  io.ErrUnexpectedEOF,
		"connection error":   errors.New("odd"),
	} {
		if got := failureKind(err); got != want {
			t.Errorf("%v read as %q, want %q", err, got, want)
		}
	}
}
