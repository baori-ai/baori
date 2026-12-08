package sqlstore

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// scanBatch bounds an expiry scan that names no limit, so a retention pass never reads the whole store.
const scanBatch = 1000

// Memory is the memory records driver over the same database: the eight calls of memory: 1, every one filtered by
// tenant inside the query. It only ever receives personal fields sealed.
type Memory struct {
	s    *Store
	name string
}

// Memory gives the memory records driver of this store, declared under the driver name.
func (s *Store) Memory(name string) *Memory {
	return &Memory{s: s, name: name}
}

// Declare says the driver speaks memory: 1 and keeps its records across a restart.
func (m *Memory) Declare() wire.Declaration {
	return wire.Declaration{Memory: wire.Version, Driver: m.name, Durable: true}
}

const recordColumns = `tenant, memory, kind, digest, version, expires, body`

// Get gives the record of a key.
func (m *Memory) Get(ctx context.Context, key wire.Key) (wire.Record, bool, error) {
	found, err := m.records(ctx, `SELECT `+recordColumns+` FROM memory_records
		WHERE tenant = ? AND memory = ? AND kind = ? AND digest = ?`, key.Tenant, key.Memory, key.SubjectKind,
		key.SubjectDigest)
	if err != nil || len(found) == 0 {
		return wire.Record{}, false, err
	}
	return found[0], true, nil
}

// PutIfVersion stores a body when the record's version is still the expected one, as a true compare-and-set in one
// transaction on disk before it answers: a first write inserts only when no record exists and a later write updates
// only the expected version, so of two writers on one version exactly one wins on every backend. A put that replaces
// another key deletes that record in the same transaction, whether it stored or the newer record won.
func (m *Memory) PutIfVersion(ctx context.Context, put wire.Put) (wire.PutResult, error) {
	replaces, err := put.CheckReplaces()
	if err != nil {
		return wire.PutResult{}, err
	}
	body, err := encode(put.Body)
	if err != nil {
		return wire.PutResult{}, err
	}
	var result wire.PutResult
	removed := false
	err = m.s.tx(ctx, true, func(tx *sql.Tx) error {
		written, err := m.compareAndSet(ctx, tx, put, body)
		if err != nil {
			return err
		}
		if replaces {
			if removed, err = m.dropReplaced(ctx, tx, *put.Replaces); err != nil {
				return err
			}
		}
		if written {
			result = wire.PutResult{Outcome: wire.OutcomeStored, Version: put.Expected + 1}
			return nil
		}
		current, err := m.version(ctx, tx, put.Key)
		result = wire.PutResult{Outcome: wire.OutcomeConflict, Version: current}
		return err
	})
	if err == nil && removed {
		err = m.s.compact()
	}
	return result, err
}

// dropReplaced deletes the record a re-keying put replaces, inside the put's transaction.
func (m *Memory) dropReplaced(ctx context.Context, tx *sql.Tx, key wire.Key) (bool, error) {
	result, err := tx.ExecContext(ctx, m.s.q(`DELETE FROM memory_records
		WHERE tenant = ? AND memory = ? AND kind = ? AND digest = ?`), key.Tenant, key.Memory, key.SubjectKind,
		key.SubjectDigest)
	if err != nil {
		return false, writeErr(err)
	}
	removed, err := result.RowsAffected()
	return removed > 0, writeErr(err)
}

// compareAndSet writes the next version and says whether it did: an insert that does nothing when the record exists,
// or an update guarded by the expected version.
func (m *Memory) compareAndSet(ctx context.Context, tx *sql.Tx, put wire.Put, body string) (bool, error) {
	key := put.Key
	var result sql.Result
	var err error
	if put.Expected == 0 {
		result, err = tx.ExecContext(ctx, m.s.q(`INSERT INTO memory_records (`+recordColumns+`)
			VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT (tenant, memory, kind, digest) DO NOTHING`), key.Tenant,
			key.Memory, key.SubjectKind, key.SubjectDigest, 1, expiresOf(put), body)
	} else {
		result, err = tx.ExecContext(ctx, m.s.q(`UPDATE memory_records SET version = ?, expires = ?, body = ?
			WHERE tenant = ? AND memory = ? AND kind = ? AND digest = ? AND version = ?`), put.Expected+1,
			expiresOf(put), body, key.Tenant, key.Memory, key.SubjectKind, key.SubjectDigest, put.Expected)
	}
	if err != nil {
		return false, writeErr(err)
	}
	changed, err := result.RowsAffected()
	return changed == 1, writeErr(err)
}

func expiresOf(put wire.Put) any {
	if put.Expires == nil {
		return nil
	}
	return nanos(*put.Expires)
}

func (m *Memory) version(ctx context.Context, tx *sql.Tx, key wire.Key) (int, error) {
	current := 0
	err := tx.QueryRowContext(ctx, m.s.q(`SELECT version FROM memory_records
		WHERE tenant = ? AND memory = ? AND kind = ? AND digest = ?`), key.Tenant, key.Memory,
		key.SubjectKind, key.SubjectDigest).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return current, writeErr(err)
}

// Delete removes one record and its index entries, compacts, and says how many it removed.
func (m *Memory) Delete(ctx context.Context, key wire.Key) (int, error) {
	return m.remove(ctx, `DELETE FROM memory_records WHERE tenant = ? AND memory = ? AND kind = ? AND digest = ?`,
		key.Tenant, key.Memory, key.SubjectKind, key.SubjectDigest)
}

// DeleteSubject removes every record about a subject in its tenant, then compacts.
func (m *Memory) DeleteSubject(ctx context.Context, subject wire.Subject) (int, error) {
	return m.remove(ctx, `DELETE FROM memory_records WHERE tenant = ? AND kind = ? AND digest = ?`,
		subject.Tenant, subject.SubjectKind, subject.SubjectDigest)
}

func (m *Memory) remove(ctx context.Context, query string, args ...any) (int, error) {
	removed := int64(0)
	err := m.s.tx(ctx, true, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, m.s.q(query), args...)
		if err != nil {
			return writeErr(err)
		}
		removed, err = result.RowsAffected()
		return writeErr(err)
	})
	if err != nil {
		return 0, err
	}
	if removed > 0 {
		err = m.s.compact()
	}
	return int(removed), err
}

// ListSubject gives every record about a subject in its tenant.
func (m *Memory) ListSubject(ctx context.Context, subject wire.Subject) ([]wire.Record, error) {
	return m.records(ctx, `SELECT `+recordColumns+` FROM memory_records WHERE tenant = ? AND kind = ? AND digest = ?`,
		subject.Tenant, subject.SubjectKind, subject.SubjectDigest)
}

// ScanExpired gives the keys of a tenant past their date by the (tenant, expires) index, at most a batch.
func (m *Memory) ScanExpired(ctx context.Context, scan wire.Scan) ([]wire.Key, error) {
	limit := scan.Limit
	if limit <= 0 {
		limit = scanBatch
	}
	found, err := m.records(ctx, `SELECT `+recordColumns+` FROM memory_records
		WHERE tenant = ? AND expires IS NOT NULL AND expires < ? ORDER BY memory, kind, digest LIMIT ?`,
		scan.Tenant, nanos(scan.Now), limit)
	keys := make([]wire.Key, 0, len(found))
	for _, record := range found {
		keys = append(keys, record.Key)
	}
	return keys, err
}

// Count says how many records a tenant holds, of one memory when it is named.
func (m *Memory) Count(ctx context.Context, of wire.CountOf) (int, error) {
	n := 0
	err := m.s.db.QueryRowContext(ctx, m.s.q(`SELECT COUNT(*) FROM memory_records
		WHERE tenant = ? AND (CAST(? AS TEXT) = '' OR memory = ?)`), of.Tenant, of.Memory, of.Memory).Scan(&n)
	return n, readErr(err)
}

// ScanRelock gives one page of a memory and subject kind in a tenant by the primary key, in digest order after the
// cursor: one bounded range read, whatever the size of the table.
func (m *Memory) ScanRelock(ctx context.Context, scan wire.RelockScan) (wire.RelockPage, error) {
	found, err := m.records(ctx, `SELECT `+recordColumns+` FROM memory_records
		WHERE tenant = ? AND memory = ? AND kind = ? AND digest > ? ORDER BY digest LIMIT ?`,
		scan.Tenant, scan.Memory, scan.Kind, scan.After, scan.Bounded()+1)
	if err != nil {
		return wire.RelockPage{}, err
	}
	return wire.PageOf(scan, found), nil
}

func readErr(err error) error {
	if err != nil {
		return errors.Join(errors.New("reading the memory records"), err)
	}
	return nil
}

func (m *Memory) records(ctx context.Context, query string, args ...any) ([]wire.Record, error) {
	rows, err := m.s.db.QueryContext(ctx, m.s.q(query), args...)
	if err != nil {
		return nil, readErr(err)
	}
	defer func() { _ = rows.Close() }()
	var found []wire.Record
	for rows.Next() {
		record, err := recordOf(rows)
		if err != nil {
			return nil, err
		}
		found = append(found, record)
	}
	slices.SortFunc(found, func(a, b wire.Record) int { return compareKeys(a.Key, b.Key) })
	return found, readErr(rows.Err())
}

func recordOf(rows *sql.Rows) (wire.Record, error) {
	var record wire.Record
	var expires sql.NullInt64
	var body string
	key := &record.Key
	if err := rows.Scan(&key.Tenant, &key.Memory, &key.SubjectKind, &key.SubjectDigest, &record.Version, &expires,
		&body); err != nil {
		return record, readErr(err)
	}
	if expires.Valid {
		at := timeOf(expires.Int64)
		record.Expires = &at
	}
	return record, decode(body, &record.Body)
}

func compareKeys(a, b wire.Key) int {
	return cmp.Or(strings.Compare(a.Tenant, b.Tenant), strings.Compare(a.Memory, b.Memory),
		strings.Compare(a.SubjectKind, b.SubjectKind), strings.Compare(a.SubjectDigest, b.SubjectDigest))
}

// MemorySteps is version 2 of every SQL store: the memory records, their expiry held in the dialect's integer type
// for epoch nanoseconds.
func MemorySteps(nanos string) []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS memory_records (tenant TEXT NOT NULL, memory TEXT NOT NULL, kind TEXT NOT NULL,
			digest TEXT NOT NULL, version INTEGER NOT NULL, expires ` + nanos + `, body TEXT NOT NULL,
			PRIMARY KEY (tenant, memory, kind, digest))`,
		`CREATE INDEX IF NOT EXISTS memory_records_expires ON memory_records (tenant, expires)`,
	}
}
