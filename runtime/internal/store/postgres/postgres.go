// Package postgres is the store on a Postgres server, named as a connection in config/connections.ts and chosen in
// config/store.ts. It runs the shared SQL store over pgx: the schema is migrated forward explicitly on start, a schema
// ahead of this guard is refused with a sentence, and errors name the connection, never its url or password.
package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/consoletable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/gatetables"
	"github.com/baori-ai/baori/runtime/internal/store/tokens"
)

// Name is the driver name the Postgres store's memory records declare.
const Name = "postgres"

// Store is the Postgres store, known by its connection name.
type Store struct {
	*sqlstore.Store
	*tokens.SQL
	*consoletable.Table
	gatetables.Tables
	connection string
	pool       *sql.DB
}

// Console gives the console sign-in store over a Postgres handle, numbering placeholders as the engine wants.
func Console(db *sql.DB) *consoletable.Table {
	return consoletable.New(consoletable.Dialect{DB: db, Q: tokens.Numbered})
}

// Gates gives the step-up challenges and the used email links over a Postgres handle, numbering placeholders.
func Gates(db *sql.DB) gatetables.Tables {
	return gatetables.New(db, tokens.Numbered, "BIGINT")
}

// ErrUnreachable marks a server the guard could not reach or sign in to.
var ErrUnreachable = errors.New("the store connection cannot be reached")

// Open connects to the server the url names, verifying its certificate unless the url says otherwise, and migrates the
// schema forward, with the pool limits given. The connection name, never the url, is what any sentence shows.
func Open(ctx context.Context, connection, address string, pool Pool) (*Store, error) {
	return openWith(ctx, connection, address, dial, pool)
}

// OpenSignedIn is Open for a server whose password is asked for before each new connection, as Cloud SQL IAM
// database authentication takes a short-lived token: password runs in pgx's before-connect hook and its answer is the
// connection's password. The url names no password.
func OpenSignedIn(
	ctx context.Context, connection, address string, pool Pool, password func(context.Context) (string, error),
) (*Store, error) {
	return openWith(ctx, connection, address, signedIn(password), pool)
}

// signedIn dials with the password asked for before each new connection.
func signedIn(password func(context.Context) (string, error)) func(pgx.ConnConfig) *sql.DB {
	return func(config pgx.ConnConfig) *sql.DB {
		return stdlib.OpenDB(config, stdlib.OptionBeforeConnect(func(ctx context.Context, each *pgx.ConnConfig) error {
			secret, err := password(ctx)
			if err != nil {
				return err
			}
			each.Password = secret
			return nil
		}))
	}
}

// The pool defaults of the long-lived store handle (RL-4cf8). They are small on purpose: a guard runs few runs at
// once, and a database shared by several guards, or reached through a pooler, has a connection budget of its own.
const (
	DefaultMaxOpenConns    = 10
	DefaultMaxIdleConns    = 5
	DefaultConnMaxLifetime = 30 * time.Minute
	DefaultConnMaxIdleTime = 5 * time.Minute
)

// The settings an operator overrides the pool defaults with, read from the guard's environment.
const (
	MaxOpenConnsSetting    = "BAORI_STORE_MAX_OPEN_CONNS"
	MaxIdleConnsSetting    = "BAORI_STORE_MAX_IDLE_CONNS"
	ConnMaxLifetimeSetting = "BAORI_STORE_CONN_MAX_LIFETIME"
	ConnMaxIdleTimeSetting = "BAORI_STORE_CONN_MAX_IDLE_TIME"
)

// DatabaseURLSetting names the whole url of the run database on a cloud install (Azure, Google Cloud and
// DigitalOcean): the guard opens its store on it when no compiled store config names another key. The url holds the
// password, so a driver keeps it as a secret, never a plain-text setting.
const DatabaseURLSetting = "BAORI_DATABASE_URL"

// Pool holds the limits set on the store's *sql.DB instead of the driver's unbounded defaults.
type Pool struct {
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
	ConnMaxIdleTime time.Duration
}

// DefaultPool is the pool with every limit at its default.
func DefaultPool() Pool {
	return Pool{
		MaxOpenConns: DefaultMaxOpenConns, MaxIdleConns: DefaultMaxIdleConns,
		ConnMaxLifetime: DefaultConnMaxLifetime, ConnMaxIdleTime: DefaultConnMaxIdleTime,
	}
}

// PoolFrom reads the pool limits from the environment: an unset setting keeps its default, a count is a whole number
// of at least 1, and a time is a Go duration such as 30m above zero. Any other value fails start naming the setting.
func PoolFrom(env func(string) string) (Pool, error) {
	pool := DefaultPool()
	for _, count := range []struct {
		setting string
		into    *int
	}{{MaxOpenConnsSetting, &pool.MaxOpenConns}, {MaxIdleConnsSetting, &pool.MaxIdleConns}} {
		if text := env(count.setting); text != "" {
			n, err := strconv.Atoi(text)
			if err != nil || n < 1 {
				return Pool{}, fmt.Errorf("%s must be a whole number of at least 1", count.setting)
			}
			*count.into = n
		}
	}
	for _, span := range []struct {
		setting string
		into    *time.Duration
	}{{ConnMaxLifetimeSetting, &pool.ConnMaxLifetime}, {ConnMaxIdleTimeSetting, &pool.ConnMaxIdleTime}} {
		if text := env(span.setting); text != "" {
			d, err := time.ParseDuration(text)
			if err != nil || d <= 0 {
				return Pool{}, fmt.Errorf("%s must be a duration above zero, such as 30m", span.setting)
			}
			*span.into = d
		}
	}
	return pool, nil
}

func (p Pool) apply(db *sql.DB) {
	db.SetMaxOpenConns(p.MaxOpenConns)
	db.SetMaxIdleConns(p.MaxIdleConns)
	db.SetConnMaxLifetime(p.ConnMaxLifetime)
	db.SetConnMaxIdleTime(p.ConnMaxIdleTime)
}

// dial makes the database handle over a parsed url. Tests dial a server held in memory instead, at the driver
// boundary, so the store is checked offline.
func dial(config pgx.ConnConfig) *sql.DB {
	return stdlib.OpenDB(config)
}

func openWith(
	ctx context.Context, connection, address string, dial func(pgx.ConnConfig) *sql.DB, pool Pool,
) (*Store, error) {
	config, err := pgx.ParseConfig(verified(address))
	if err != nil {
		return nil, fmt.Errorf("the store connection %s has a url this guard cannot read; check it in the environment",
			connection)
	}
	if err := Extended(config, "the store connection "+connection); err != nil {
		return nil, err
	}
	db := dial(*config)
	pool.apply(db)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("%w: %s did not answer or refused to sign in; check that the server is up and the url "+
			"in the environment is right", ErrUnreachable, connection)
	}
	opened, sqlTokens, err := Opened(ctx, db, connection)
	if err != nil {
		return nil, err
	}
	return &Store{
		Store: opened, SQL: sqlTokens, Table: Console(db), Tables: Gates(db), connection: connection, pool: db,
	}, nil
}

// Opened migrates the database forward over the reused Postgres dialect and gives the shared SQL store and its token
// statements, closing the handle when it cannot. A transport over Aurora Postgres, such as the Data API store, calls
// it so the migration and the handle wiring live in one place.
func Opened(ctx context.Context, db *sql.DB, connection string) (*sqlstore.Store, *tokens.SQL, error) {
	opened, err := sqlstore.New(ctx, db, connection, Dialect())
	if err != nil {
		_ = db.Close()
		return nil, nil, err
	}
	return opened, tokens.New(db, true), nil
}

// Room says how many more connections the pool can give out now, so a loop runs no more lanes than the store can serve.
// The second answer is false for a pool with no limit.
func (s *Store) Room() (int, bool) {
	stats := s.pool.Stats()
	return max(0, stats.MaxOpenConnections-stats.InUse), stats.MaxOpenConnections > 0
}

// Connection is the connection name the store was opened under.
func (s *Store) Connection() string {
	return s.connection
}

// Dialect is the shared Postgres dialect the SQL store runs on: the schema steps, numbered placeholders, hex scopes,
// the add-column clause, the row lock and its wait, and search by words and by meaning. Any transport over Aurora
// Postgres, such as the Data API store, reuses it unchanged, since the engine is the same and only the transport
// differs.
func Dialect() sqlstore.Dialect {
	return sqlstore.Dialect{
		Steps: steps(), Numbered: true, HexScopes: true, AddsColumnIfMissing: true,
		ForUpdate: " FOR UPDATE", LockWait: `SET LOCAL lock_timeout = '5s'`, Words: words(), Meaning: meaning(),
		Field: field,
	}
}

// field reads one field of a document as Postgres does.
func field(name string) string {
	return `CASE WHEN doc IS JSON OBJECT THEN COALESCE((doc::json -> '` + name + `')::text, '') ELSE '' END`
}

// verified asks for a verified certificate when the url names no TLS mode, so the password is only sent to the server
// the url names, inside TLS. pgx signs in with SCRAM-SHA-256 when the server asks for it.
func verified(address string) string {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Query().Has("sslmode") {
		return address
	}
	query := parsed.Query()
	query.Set("sslmode", "verify-full")
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

// Verified is a url with the store's TLS rule applied: a verified certificate asked for unless the url names its own
// TLS mode. The statements of a postgres connection open their url with the same rule.
func Verified(address string) string {
	return verified(address)
}

// QueryModeSetting is the url setting pgx reads its query mode from.
const QueryModeSetting = "default_query_exec_mode"

// ErrSimpleProtocol marks a url that asks for the simple query protocol, which writes values into the query text
// instead of sending them as bound parameters.
var ErrSimpleProtocol = errors.New("the url asks for the simple query protocol")

// Extended refuses a parsed url whose query mode is the simple protocol, so every value goes to the server as a bound
// parameter (RL-785f). The url is never overridden quietly: the refusal names the setting and the value to remove.
// Both the store and the statements of a postgres connection call it after pgx.ParseConfig, so they cannot drift.
func Extended(config *pgx.ConnConfig, who string) error {
	if config.DefaultQueryExecMode != pgx.QueryExecModeSimpleProtocol {
		return nil
	}
	return fmt.Errorf("%w: %s sets %s=simple_protocol, which this guard refuses; remove %s from the url in the "+
		"environment so values are sent as bound parameters", ErrSimpleProtocol, who, QueryModeSetting, QueryModeSetting)
}

// Version reads the schema version the server records, for doctor.
func Version(ctx context.Context, connection, address string) (int, int, error) {
	look, err := Look(ctx, connection, address)
	return look.Version, look.Current, err
}

// Looked is what doctor reads of a Postgres store: its schema version and the guard's, and why search by meaning is
// off, empty when it is on.
type Looked struct {
	Version    int
	Current    int
	MeaningOff string
}

// Look opens the store as the guard would and reads what doctor shows of it.
func Look(ctx context.Context, connection, address string) (Looked, error) {
	return lookWith(ctx, connection, address, dial)
}

func lookWith(ctx context.Context, connection, address string, dial func(pgx.ConnConfig) *sql.DB) (Looked, error) {
	s, err := openWith(ctx, connection, address, dial, DefaultPool())
	if err != nil {
		return Looked{Current: len(steps())}, err
	}
	defer func() { _ = s.Close() }()
	found, err := s.Version(ctx)
	return Looked{Version: found, Current: s.Current(), MeaningOff: s.MeaningOff()}, err
}
