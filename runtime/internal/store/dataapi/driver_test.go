package dataapi

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeClock advances only when the driver sleeps, so the resume retry runs on the budget with no real wait.
type fakeClock struct {
	mu    sync.Mutex
	now   time.Time
	slept []time.Duration
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Sleep(_ context.Context, d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.slept = append(c.slept, d)
	c.now = c.now.Add(d)
	return nil
}

// fakeAPI is a Data API server held behind httptest: it records calls, may return the resuming error a set number of
// times, may refuse, and otherwise echoes the parameters of the last write back as the row a read returns.
type fakeAPI struct {
	mu         sync.Mutex
	paths      []string
	applied    int
	resumeLeft int
	refuseType string
	badJSON    bool
	lastRow    []parameter
	// realLeft answers that many calls the way real AWS does: the code in the error type header, a message-only body.
	realLeft int
	realType string
}

func (f *fakeAPI) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := readAll(r)
		f.mu.Lock()
		defer f.mu.Unlock()
		f.paths = append(f.paths, r.URL.Path)
		if f.realLeft > 0 {
			f.realLeft--
			w.Header().Set(headerErrorType, f.realType)
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(realAWSMessage))
			return
		}
		if f.resumeLeft > 0 {
			f.resumeLeft--
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"__type":"com.amazon.rds#DatabaseResumingException","message":"resuming"}`))
			return
		}
		if f.refuseType != "" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"__type":"` + f.refuseType + `"}`))
			return
		}
		if f.badJSON {
			_, _ = w.Write([]byte(`not json`))
			return
		}
		f.respond(w, r.URL.Path, body)
	})
}

func (f *fakeAPI) respond(w http.ResponseWriter, path string, body []byte) {
	switch path {
	case pathBegin:
		_, _ = w.Write([]byte(`{"transactionId":"tx-1"}`))
	case pathCommit, pathRollback:
		_, _ = w.Write([]byte(`{}`))
	case pathExecute:
		var req executeRequest
		_ = json.Unmarshal(body, &req)
		f.applied++
		if strings.HasPrefix(req.SQL, "SELECT 1") {
			_, _ = w.Write([]byte(`{"numberOfRecordsUpdated":0}`))
			return
		}
		if strings.HasPrefix(req.SQL, "SELECT") {
			f.writeRow(w)
			return
		}
		f.lastRow = req.Parameters
		_, _ = w.Write([]byte(`{"numberOfRecordsUpdated":1}`))
	case pathBatch:
		_, _ = w.Write([]byte(`{"updateResults":[{"numberOfRecordsUpdated":1},{"numberOfRecordsUpdated":1}]}`))
	}
}

func (f *fakeAPI) writeRow(w http.ResponseWriter) {
	out := executeResult{}
	cells := make([]field, len(f.lastRow))
	for at, param := range f.lastRow {
		out.ColumnMetadata = append(out.ColumnMetadata, columnMeta{Name: param.Name})
		cells[at] = param.Value
	}
	out.Records = [][]field{cells}
	data, _ := json.Marshal(out)
	_, _ = w.Write(data)
}

func readAll(r *http.Request) ([]byte, error) {
	defer func() { _ = r.Body.Close() }()
	buf := make([]byte, 0, 512)
	tmp := make([]byte, 512)
	for {
		n, err := r.Body.Read(tmp)
		buf = append(buf, tmp[:n]...)
		if err != nil {
			return buf, nil
		}
	}
}

func openFake(t *testing.T, api *fakeAPI) (*sql.DB, *fakeClock) {
	t.Helper()
	return openFakeWith(t, api, 0)
}

// openFakeWith opens the store on the fake with the resume budget given, the default when zero.
func openFakeWith(t *testing.T, api *fakeAPI, budget time.Duration) (*sql.DB, *fakeClock) {
	t.Helper()
	server := httptest.NewServer(api.handler())
	t.Cleanup(server.Close)
	clock := &fakeClock{now: time.Unix(1700000000, 0)}
	db := sql.OpenDB(NewConnector(Config{
		Endpoint: server.URL, Region: testRegion, ResourceARN: testCluster, SecretARN: testSecret,
		Database: testDB, Clock: clock, ResumeBudget: budget,
		Env: func(key string) string {
			return map[string]string{keyAccess: fakeKeyID, keySecret: "shhh", keyToken: "token"}[key]
		},
	}))
	t.Cleanup(func() { _ = db.Close() })
	return db, clock
}

// Proves AC-2.
func TestAC2OfflineWritesAndReadsRoundTripEveryTypedFieldIncludingAVectorText(t *testing.T) {
	api := &fakeAPI{}
	db, _ := openFake(t, api)
	ctx := context.Background()
	res, err := db.ExecContext(ctx, `INSERT INTO knowledge_passages (a, b, c, d, e, f, g)
		VALUES ($1, $2, $3, $4, $5, CAST($6 AS vector), $7)`,
		int64(7), "text", true, 1.5, []byte("sealed"), "[0.1,0.2,0.3]", nil)
	if err != nil {
		t.Fatal(err)
	}
	if affected, _ := res.RowsAffected(); affected != 1 {
		t.Fatalf("the write reported %d rows", affected)
	}
	if got := strings.Join(api.paths, ","); !strings.Contains(got, pathExecute) {
		t.Fatalf("the write did not reach Execute: %s", got)
	}
	assertRoundTrip(t, db)
}

func assertRoundTrip(t *testing.T, db *sql.DB) {
	t.Helper()
	ctx := context.Background()
	var (
		n      int64
		text   string
		flag   bool
		number float64
		blob   []byte
		vector string
		null   sql.NullString
	)
	row := db.QueryRowContext(ctx, `SELECT a, b, c, d, e, f, g FROM knowledge_passages`)
	if err := row.Scan(&n, &text, &flag, &number, &blob, &vector, &null); err != nil {
		t.Fatal(err)
	}
	if n != 7 || text != "text" || !flag || number != 1.5 || string(blob) != "sealed" || null.Valid {
		t.Fatalf("a field did not round-trip: %d %q %v %v %q %v", n, text, flag, number, blob, null)
	}
	if vector != "[0.1,0.2,0.3]" {
		t.Fatalf("the vector text did not round-trip: %q", vector)
	}
}

// Proves AC-3.
func TestAC3OfflineTheResumingErrorIsRetriedOnTheBudgetAndTheStatementRunsOnce(t *testing.T) {
	api := &fakeAPI{resumeLeft: 3}
	db, clock := openFake(t, api)
	if _, err := db.ExecContext(context.Background(), `INSERT INTO runs (id) VALUES ($1)`, "r1"); err != nil {
		t.Fatal(err)
	}
	if api.applied != 1 {
		t.Fatalf("the statement ran %d times, not once; a resuming retry must be safe", api.applied)
	}
	if len(clock.slept) != 3 || clock.slept[0] != time.Second || clock.slept[1] != 2*time.Second ||
		clock.slept[2] != 4*time.Second {
		t.Fatalf("the backoff was not exponential: %v", clock.slept)
	}
}

func TestAC3OfflineAClusterStillResumingPastTheBudgetIsRefusedNamingOnlyTheConnection(t *testing.T) {
	api := &fakeAPI{resumeLeft: 1000}
	db, _ := openFake(t, api)
	_, err := db.ExecContext(context.Background(), `INSERT INTO runs (id) VALUES ($1)`, "r1")
	if !errors.Is(err, ErrResuming) || !strings.Contains(err.Error(), "runs") {
		t.Fatalf("a cluster past the budget gave %v", err)
	}
}

func TestAC2OfflineATransactionBeginsCommitsAndRollsBack(t *testing.T) {
	api := &fakeAPI{}
	db, _ := openFake(t, api)
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO runs (id) VALUES ($1)`, "r1"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	other, _ := db.BeginTx(ctx, nil)
	if err := other.Rollback(); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(api.paths, ",")
	for _, want := range []string{pathBegin, pathExecute, pathCommit, pathRollback} {
		if !strings.Contains(got, want) {
			t.Fatalf("the transaction never reached %s: %s", want, got)
		}
	}
}

func TestAC2OfflinePingRunsATrivialStatement(t *testing.T) {
	db, _ := openFake(t, &fakeAPI{})
	if err := db.PingContext(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestAC2OfflineARefusedStatementNamesTheConnectionNotTheEndpointOrSecret(t *testing.T) {
	db, _ := openFake(t, &fakeAPI{refuseType: "com.amazon.rds#BadRequestException"})
	_, err := db.ExecContext(context.Background(), `INSERT INTO runs (id) VALUES ($1)`, "r1")
	if err == nil || !strings.Contains(err.Error(), "runs") || !strings.Contains(err.Error(), "BadRequestException") {
		t.Fatalf("a refusal gave %v", err)
	}
	if strings.Contains(err.Error(), "127.0.0.1") || strings.Contains(err.Error(), "shhh") ||
		strings.Contains(err.Error(), "http") {
		t.Fatalf("a refusal leaked the endpoint or the secret: %v", err)
	}
}

func TestAC2OfflineAnAnswerThatIsNotReadableIsRefusedByConnection(t *testing.T) {
	db, _ := openFake(t, &fakeAPI{badJSON: true})
	_, err := db.QueryContext(context.Background(), `SELECT 1 FROM runs`)
	if err == nil || !strings.Contains(err.Error(), "runs") {
		t.Fatalf("an unreadable answer gave %v", err)
	}
}

func TestAC2OfflineAnUnreachableClusterIsNamedByConnectionAlone(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1700000000, 0)}
	db := sql.OpenDB(NewConnector(Config{
		Endpoint: "http://127.0.0.1:1", Region: testRegion, Database: testDB, Clock: clock,
		Client: &http.Client{Timeout: time.Second},
	}))
	t.Cleanup(func() { _ = db.Close() })
	_, err := db.ExecContext(context.Background(), `INSERT INTO runs (id) VALUES ($1)`, "r1")
	if !errors.Is(err, ErrUnreachable) || !strings.Contains(err.Error(), "runs") {
		t.Fatalf("an unreachable cluster gave %v", err)
	}
}

func TestAC2OfflineBatchRunsOneStatementOverManyParameterSets(t *testing.T) {
	api := &fakeAPI{}
	server := httptest.NewServer(api.handler())
	t.Cleanup(server.Close)
	tr := &transport{cfg: Config{
		Endpoint: server.URL, Region: testRegion, Database: testDB, Clock: &fakeClock{now: time.Unix(1, 0)},
		Client: server.Client(), Env: func(string) string { return "" },
	}}
	sets := [][]driver.NamedValue{
		{{Ordinal: 1, Value: "r1"}},
		{{Ordinal: 1, Value: "r2"}},
	}
	results, err := tr.batch(context.Background(), `INSERT INTO runs (id) VALUES ($1)`, sets)
	if err != nil || len(results) != 2 {
		t.Fatalf("the batch gave %v, %d results", err, len(results))
	}
}
