package egretsettings

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

// Setting names the settings database user's Postgres address; its _FILE form is honoured. Unset, the connector has
// no egret_settings: nothing is migrated and the report leaves settings_schema_version out.
const Setting = "BAORI_EGRET_SETTINGS_DATABASE_URL"

// ErrNotSet marks a call on the settings database when the setting is unset: nothing is kept.
var ErrNotSet = errors.New(Setting + " is not set, so the connector keeps no audit records")

// lockKey is the advisory lock every runner takes before it reads or applies a migration.
const lockKey int64 = 0x6567726574736574

// recordedAt is how Egret writes an event's time: UTC to the microsecond, exactly as hashed.
const recordedAt = "2006-01-02T15:04:05.000000Z"

// DB is the egret_settings schema reached as the settings database user, search_path pinned to egret_settings. It
// runs the migrations and keeps the delivered audit chain. It never connects as the connector's own store user.
type DB struct{ db *sql.DB }

// Open reads the setting and gives the settings database, or nil when the setting is unset. A value that is not a
// Postgres address is refused with a sentence that names the setting and never the value.
func Open(env func(string) string) (*DB, error) {
	address := egret.Secret(env, Setting)
	if address == "" {
		return nil, nil //nolint:nilnil // an unset setting means no egret_settings, which is not an error
	}
	config, err := pgx.ParseConfig(address)
	if err != nil {
		return nil, fmt.Errorf("%s is not a Postgres address the connector can read", Setting)
	}
	config.RuntimeParams["search_path"] = Schema
	return &DB{db: stdlib.OpenDB(*config)}, nil
}

// Close closes the database; a nil DB has nothing to close.
func (d *DB) Close() error {
	if d == nil {
		return nil
	}
	return d.db.Close()
}

// Migrate applies the bundled migrations. A nil DB applies nothing and reports no version.
func (d *DB) Migrate(ctx context.Context) (Result, error) {
	if d == nil {
		return Result{}, nil
	}
	return Run(ctx, d, Bundled())
}

// Locked holds the session advisory lock on one connection for the whole pass, then releases it. The schema must
// already exist, made by the console and owned by the settings user; the runner never creates it.
func (d *DB) Locked(ctx context.Context, run func(Session) error) error {
	conn, err := d.db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("the egret_settings database named by %s could not be reached: %w", Setting, err)
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.ExecContext(ctx, `select pg_advisory_lock($1)`, lockKey); err != nil {
		return fmt.Errorf("the egret_settings migration lock could not be taken: %w", err)
	}
	defer func() { _, _ = conn.ExecContext(context.WithoutCancel(ctx), `select pg_advisory_unlock($1)`, lockKey) }()
	var exists bool
	if err := conn.QueryRowContext(ctx, `select exists (select 1 from pg_namespace where nspname = $1)`,
		Schema).Scan(&exists); err != nil || !exists {
		return errors.Join(fmt.Errorf("the schema %s does not exist; the console makes it, owned by the user %s "+
			"names", Schema, Setting), err)
	}
	return run(session{conn: conn})
}

type session struct{ conn *sql.Conn }

// Applied reads schema_versions: none before the first file made it, and an empty checksum where the column is not
// there yet, which the runner then refuses as a mismatch.
func (s session) Applied(ctx context.Context) ([]Applied, error) {
	var table, column bool
	if err := s.conn.QueryRowContext(ctx, `select to_regclass('egret_settings.schema_versions') is not null,
		exists (select 1 from information_schema.columns where table_schema = 'egret_settings'
		and table_name = 'schema_versions' and column_name = 'checksum')`).Scan(&table, &column); err != nil || !table {
		return nil, err
	}
	query := `select version, '' from egret_settings.schema_versions`
	if column {
		query = `select version, coalesce(trim(checksum), '') from egret_settings.schema_versions`
	}
	rows, err := s.conn.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Applied
	for rows.Next() {
		var a Applied
		if err := rows.Scan(&a.Version, &a.Checksum); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Apply runs one file and records its version and checksum in the same transaction, all or none. The checksum column
// is added to Egret's schema_versions the first time, an expand-only change Egret's own reads ignore.
func (s session) Apply(ctx context.Context, m Migration) error {
	tx, err := s.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, step := range []struct {
		query string
		args  []any
	}{
		{m.SQL, nil},
		{`alter table egret_settings.schema_versions add column if not exists checksum char(64)`, nil},
		{`insert into egret_settings.schema_versions (version, name, checksum) values ($1, $2, $3)
			on conflict (version) do update set checksum = excluded.checksum`, []any{m.Version, m.Name, m.Checksum}},
	} {
		if _, err := tx.ExecContext(ctx, step.query, step.args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Head is the last event stored for a company: its sequence and hash, zero before the first.
type Head struct {
	Sequence int64
	Hash     string
}

// Stored is an event already held at a sequence: its ULID and hash.
type Stored struct {
	ULID string
	Hash string
}

// Plan checks a batch against the stored head and the events already held in its range, and gives the events to
// store, or an error that stores nothing.
type Plan func(head Head, stored map[int64]Stored) ([]egret.AuditEvent, error)

// Append stores a company's events in one transaction with their chain check: the company's chain is locked, its head
// and the events held between first and last are read, plan decides, and what plan gives is inserted, all or none.
// audit_chain is unique on (company_ulid, sequence) and append-only; this package has no delete.
func (d *DB) Append(ctx context.Context, company string, first, last int64, plan Plan) error {
	if d == nil {
		return ErrNotSet
	}
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `select pg_advisory_xact_lock(hashtextextended($1, 0))`,
		"egret_settings.audit_chain:"+company); err != nil {
		return err
	}
	head, err := headOf(ctx, tx, company)
	if err != nil {
		return err
	}
	stored, err := storedIn(ctx, tx, company, first, last)
	if err != nil {
		return err
	}
	events, err := plan(head, stored)
	if err != nil {
		return err
	}
	for _, e := range events {
		if err := insert(ctx, tx, company, e); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Head reads a company's stored head.
func (d *DB) Head(ctx context.Context, company string) (Head, error) {
	if d == nil {
		return Head{}, ErrNotSet
	}
	return headOf(ctx, d.db, company)
}

type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func headOf(ctx context.Context, q querier, company string) (Head, error) {
	var head Head
	err := q.QueryRowContext(ctx, `select sequence, trim(hash) from egret_settings.audit_chain
		where company_ulid = $1 order by sequence desc limit 1`, company).Scan(&head.Sequence, &head.Hash)
	if errors.Is(err, sql.ErrNoRows) {
		return Head{}, nil
	}
	return head, err
}

func storedIn(ctx context.Context, tx *sql.Tx, company string, first, last int64) (map[int64]Stored, error) {
	rows, err := tx.QueryContext(ctx, `select sequence, trim(ulid), trim(hash) from egret_settings.audit_chain
		where company_ulid = $1 and sequence between $2 and $3`, company, first, last)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	stored := map[int64]Stored{}
	for rows.Next() {
		var seq int64
		var s Stored
		if err := rows.Scan(&seq, &s.ULID, &s.Hash); err != nil {
			return nil, err
		}
		stored[seq] = s
	}
	return stored, rows.Err()
}

func insert(ctx context.Context, tx *sql.Tx, company string, e egret.AuditEvent) error {
	at, err := time.Parse(recordedAt, e.RecordedAt)
	if err != nil {
		return fmt.Errorf("audit event %d has a time Egret does not write", e.Sequence)
	}
	var codes any
	if len(e.Codes) > 0 {
		raw, _ := json.Marshal(e.Codes)
		codes = string(raw)
	}
	_, err = tx.ExecContext(ctx, `insert into egret_settings.audit_chain (ulid, company_ulid, sequence, recorded_at,
		code, actor_kind, actor_id, subject_kind, subject_id, object_kind, object_id, reason, codes, previous_hash, hash)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)`,
		e.ULID, company, e.Sequence, at, e.Code, e.ActorKind, e.ActorID, e.SubjectKind, e.SubjectID, e.ObjectKind,
		e.ObjectID, e.Reason, codes, e.PreviousHash, e.Hash)
	return err
}
