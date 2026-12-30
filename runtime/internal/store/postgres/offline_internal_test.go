package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

const offlineURL = "postgres://ann@db.example/shop?sslmode=disable"

var errRefused = errors.New("the server refused the statement")

// server is a Postgres server held in memory behind the database/sql driver boundary: it keeps the schema version,
// may hold the vector extension in a schema, and may refuse one statement.
type server struct {
	mu      sync.Mutex
	version int64
	vector  string
	refuse  string
	ran     []string
}

func (s *server) Connect(context.Context) (driver.Conn, error) { return conn{s}, nil }

func (s *server) Driver() driver.Driver { return nil }

type conn struct{ s *server }

func (conn) Prepare(string) (driver.Stmt, error) { return nil, errRefused }

func (conn) Close() error { return nil }

func (conn) Begin() (driver.Tx, error) { return tx{}, nil }

func (conn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) { return tx{}, nil }

func (c conn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	c.s.ran = append(c.s.ran, query)
	if c.s.refuse != "" && strings.Contains(query, c.s.refuse) {
		return nil, errRefused
	}
	if strings.HasPrefix(query, "INSERT INTO baori_schema") {
		c.s.version, _ = args[0].Value.(int64)
	}
	return driver.RowsAffected(0), nil
}

func (c conn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	switch {
	case strings.Contains(query, "MAX(version)"):
		return &rows{values: []driver.Value{c.s.version}}, nil
	case strings.Contains(query, "pg_extension") && c.s.vector != "":
		return &rows{values: []driver.Value{c.s.vector}}, nil
	}
	return &rows{}, nil
}

type tx struct{}

func (tx) Commit() error { return nil }

func (tx) Rollback() error { return nil }

type rows struct{ values []driver.Value }

func (r *rows) Columns() []string { return make([]string, max(len(r.values), 1)) }

func (*rows) Close() error { return nil }

func (r *rows) Next(dest []driver.Value) error {
	if len(r.values) == 0 {
		return io.EOF
	}
	copy(dest, r.values)
	r.values = nil
	return nil
}

// to dials s whatever the url names.
func to(s *server) func(pgx.ConnConfig) *sql.DB {
	return func(pgx.ConnConfig) *sql.DB { return sql.OpenDB(s) }
}

func TestAC36OfflineAFreshServerIsMigratedThroughEveryStepAndSearchesByMeaning(t *testing.T) {
	s := &server{vector: "extensions"}
	look, err := lookWith(context.Background(), "orders-db", offlineURL, to(s))
	if err != nil || look.Version != len(steps()) || look.Current != len(steps()) || look.MeaningOff != "" {
		t.Fatalf("doctor read %+v (%v)", look, err)
	}
	all := strings.Join(s.ran, "\n")
	for _, want := range []string{
		"CREATE TABLE IF NOT EXISTS runs", "CREATE TABLE IF NOT EXISTS memory_records",
		"CREATE TABLE IF NOT EXISTS knowledge_passages", "CREATE TABLE IF NOT EXISTS buckets", `"extensions".vector`,
		"VALUES ($1)", "ALTER TABLE runs ADD COLUMN IF NOT EXISTS agent TEXT",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("the server never ran %s", want)
		}
	}
	opened, err := openWith(context.Background(), "orders-db", offlineURL, to(s), DefaultPool())
	if err != nil || opened.Connection() != "orders-db" {
		t.Fatalf("opening again gave %v", err)
	}
	_ = opened.Close()
}

func TestAC36OfflineAServerWithoutTheVectorExtensionSearchesByWordsAndSaysWhy(t *testing.T) {
	if look, err := lookWith(context.Background(), "orders-db", offlineURL, to(&server{})); err != nil ||
		look.MeaningOff != ErrNoVector.Error() {
		t.Fatalf("doctor read %+v (%v)", look, err)
	}
}

func TestAC36OfflineAServerThatRefusesAMigrationOrIsAheadIsRefusedNamingOnlyTheConnection(t *testing.T) {
	for name, s := range map[string]*server{
		"refused": {refuse: "CREATE TABLE IF NOT EXISTS knowledge_sets"},
		"ahead":   {version: int64(len(steps()) + 1)},
	} {
		_, err := openWith(context.Background(), "orders-db", offlineURL, to(s), DefaultPool())
		if err == nil || !strings.Contains(err.Error(), "orders-db") || strings.Contains(err.Error(), "db.example") {
			t.Errorf("a %s migration gave %v", name, err)
		}
	}
}

func TestAC36OfflineWordsAreMatchedByTheirStartAndRanked(t *testing.T) {
	w := words()
	if got := w.Match([]string{"refund", "days"}); got != "refund:* | days:*" {
		t.Fatalf("the words matched as %q", got)
	}
	if !strings.Contains(w.Query, "ts_rank") {
		t.Fatal("the words are not ranked")
	}
}

func TestAC3AStoreURLAskingForTheSimpleQueryModeFailsStartNamingTheSetting(t *testing.T) {
	dialled := false
	dial := func(config pgx.ConnConfig) *sql.DB {
		dialled = true
		if config.DefaultQueryExecMode == pgx.QueryExecModeSimpleProtocol {
			t.Fatal("a simple query mode url was dialled")
		}
		return sql.OpenDB(&server{})
	}
	simple := offlineURL + "&default_query_exec_mode=simple_protocol"
	_, err := openWith(context.Background(), "orders-db", simple, dial, DefaultPool())
	if !errors.Is(err, ErrSimpleProtocol) || !strings.Contains(err.Error(), QueryModeSetting) ||
		!strings.Contains(err.Error(), "orders-db") || strings.Contains(err.Error(), "db.example") || dialled {
		t.Fatalf("a simple query mode url gave %v", err)
	}
	opened, err := openWith(context.Background(), "orders-db", offlineURL, dial, DefaultPool())
	if err != nil || !dialled {
		t.Fatalf("a plain url gave %v", err)
	}
	_ = opened.Close()
}

func TestAC4ThePoolUsesItsDefaultsTheOperatorsSettingsAndRefusesAnInvalidOneByName(t *testing.T) {
	none := func(string) string { return "" }
	if pool, err := PoolFrom(none); err != nil || pool != DefaultPool() {
		t.Fatalf("no settings gave %+v, %v", pool, err)
	}
	set := map[string]string{
		MaxOpenConnsSetting: "4", MaxIdleConnsSetting: "2", ConnMaxLifetimeSetting: "1h", ConnMaxIdleTimeSetting: "90s",
	}
	pool, err := PoolFrom(func(key string) string { return set[key] })
	want := Pool{MaxOpenConns: 4, MaxIdleConns: 2, ConnMaxLifetime: time.Hour, ConnMaxIdleTime: 90 * time.Second}
	if err != nil || pool != want {
		t.Fatalf("operator settings gave %+v, %v", pool, err)
	}
	for setting, value := range map[string]string{
		MaxOpenConnsSetting: "many", MaxIdleConnsSetting: "0", ConnMaxLifetimeSetting: "soon", ConnMaxIdleTimeSetting: "-1s",
	} {
		_, err := PoolFrom(func(key string) string {
			if key == setting {
				return value
			}
			return ""
		})
		if err == nil || !strings.Contains(err.Error(), setting) {
			t.Fatalf("%s=%s gave %v", setting, value, err)
		}
	}
}

func TestAC4TheStoreHandleCarriesThePoolLimits(t *testing.T) {
	want := Pool{MaxOpenConns: 4, MaxIdleConns: 2, ConnMaxLifetime: time.Hour, ConnMaxIdleTime: 90 * time.Second}
	var db *sql.DB
	dial := func(pgx.ConnConfig) *sql.DB {
		db = sql.OpenDB(&server{})
		return db
	}
	opened, err := openWith(context.Background(), "orders-db", offlineURL, dial, want)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = opened.Close() }()
	if got := db.Stats().MaxOpenConnections; got != want.MaxOpenConns {
		t.Fatalf("the store handle allows %d open connections", got)
	}
}

// @obligation AC-60
func TestAC60TheStoreSaysHowManyConnectionsItsPoolHasFreeAndAPoolWithNoLimitSaysNothing(t *testing.T) {
	pool := sql.OpenDB(&server{})
	defer func() { _ = pool.Close() }()
	s := &Store{pool: pool}
	if free, limited := s.Room(); limited || free != 0 {
		t.Errorf("a pool with no limit said %d free, limited %v", free, limited)
	}
	pool.SetMaxOpenConns(3)
	held, err := pool.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if free, limited := s.Room(); !limited || free != 2 {
		t.Errorf("one of three connections in use said %d free, limited %v", free, limited)
	}
	_ = held.Close()
	if free, _ := s.Room(); free != 3 {
		t.Errorf("an idle pool of three said %d free", free)
	}
}
