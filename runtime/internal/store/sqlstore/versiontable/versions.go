package versiontable

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/hooks"
)

// Versions is hooks.Versions over entry_versions: each row one kept version of a memory or knowledge entry, keyed by
// tenant first, and only the last hooks.KeepVersions of an entry stay.
type Versions struct {
	d Dialect
}

var _ hooks.Versions = (*Versions)(nil)

// New gives the entry versions over a store's dialect.
func New(d Dialect) *Versions {
	return &Versions{d: d}
}

// Parts is what a SQL store gives the version 14 table packages: sqlstore.Store's TableParts.
type Parts interface {
	TableParts() (*sql.DB, func(context.Context, bool, func(*sql.Tx) error) error, func(string) string)
}

// Of gives the entry versions of a SQL store.
func Of(store Parts) *Versions {
	db, tx, q := store.TableParts()
	return New(Dialect{DB: db, Tx: tx, Q: q})
}

// ErrStore marks entry versions the store could not read or write.
var ErrStore = errors.New("the run database could not keep the entry versions")

func storeErr(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w: %w", ErrStore, err)
}

const columns = `tenant, family, set_name, entry, version, body, origin, state, lesson, evidence, approved_by,
	written_by, run, subject_kind, subject_digest, undo_of, at`

const sameEntry = `tenant = ? AND family = ? AND set_name = ? AND entry = ?`

func refArgs(ref hooks.EntryRef) []any {
	return []any{ref.Tenant, ref.Family, ref.Set, ref.Entry}
}

// Record keeps a version in one transaction, refusing one already kept with hooks.ErrConflict, and forgets every
// version of the entry older than the last hooks.KeepVersions.
func (v *Versions) Record(ctx context.Context, version hooks.Version) error {
	p := version.Provenance
	args := append(refArgs(version.Ref), version.Version, string(version.Body), string(p.Origin), p.State,
		nullable(p.Lesson), evidenceText(p.Evidence), nullable(p.ApprovedBy), nullable(p.WrittenBy), nullable(p.Run),
		nullable(version.SubjectKind), nullable(version.SubjectDigest), undoOf(version.UndoOf),
		version.At.UTC().UnixNano())
	return v.d.Tx(ctx, true, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, v.d.Q(`INSERT INTO entry_versions (`+columns+`) VALUES
			(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`), args...)
		if err != nil {
			return storeErr(err)
		}
		if added, err := result.RowsAffected(); err != nil || added == 0 {
			return fmt.Errorf("%w: version %d of the entry is kept already", hooks.ErrConflict, version.Version)
		}
		keep := append(refArgs(version.Ref), refArgs(version.Ref)...)
		_, err = tx.ExecContext(ctx, v.d.Q(`DELETE FROM entry_versions WHERE `+sameEntry+` AND version NOT IN
			(SELECT version FROM entry_versions WHERE `+sameEntry+` ORDER BY version DESC LIMIT ?)`),
			append(keep, hooks.KeepVersions)...)
		return storeErr(err)
	})
}

// List gives the entry's versions newest first, at most limit, hooks.KeepVersions when limit is zero or less.
func (v *Versions) List(ctx context.Context, ref hooks.EntryRef, limit int) ([]hooks.Version, error) {
	if limit <= 0 {
		limit = hooks.KeepVersions
	}
	return v.query(ctx, `SELECT `+columns+` FROM entry_versions WHERE `+sameEntry+` ORDER BY version DESC LIMIT ?`,
		append(refArgs(ref), limit)...)
}

// Get gives one version of an entry, and false when it is not kept.
func (v *Versions) Get(ctx context.Context, ref hooks.EntryRef, version int) (hooks.Version, bool, error) {
	found, err := v.query(ctx, `SELECT `+columns+` FROM entry_versions WHERE `+sameEntry+` AND version = ?`,
		append(refArgs(ref), version)...)
	if err != nil || len(found) == 0 {
		return hooks.Version{}, false, err
	}
	return found[0], true, nil
}

// EraseSubject forgets every version of a subject in a tenant and says how many it forgot.
func (v *Versions) EraseSubject(ctx context.Context, tenant, subjectKind, subjectDigest string) (int, error) {
	result, err := v.d.DB.ExecContext(ctx, v.d.Q(`DELETE FROM entry_versions WHERE tenant = ? AND subject_kind = ?
		AND subject_digest = ?`), tenant, subjectKind, subjectDigest)
	if err != nil {
		return 0, storeErr(err)
	}
	gone, err := result.RowsAffected()
	return int(gone), storeErr(err)
}

// Learned gives one page of a tenant's learned entries, each as its newest version, in entry order, within one set
// when set is named, with the cursor of the next page, empty on the last. The cursor is the last entry's id.
func (v *Versions) Learned(ctx context.Context, tenant, set, cursor string,
	limit int,
) ([]hooks.Version, string, error) {
	if limit <= 0 || limit > hooks.KeepVersions*10 {
		limit = hooks.KeepVersions * 10
	}
	after := hooks.EntryRef{}
	if cursor != "" {
		parsed, err := hooks.ParseEntryRef(cursor)
		if err != nil || parsed.Tenant != tenant {
			return nil, "", fmt.Errorf("%w: the cursor %q", hooks.ErrBadRef, cursor)
		}
		after = parsed
	}
	found, err := v.query(ctx, `SELECT `+columns+` FROM entry_versions e WHERE tenant = ?
		AND (CAST(? AS TEXT) = '' OR set_name = ?) AND origin = ? AND version = (SELECT MAX(version)
		FROM entry_versions n WHERE n.tenant = e.tenant AND n.family = e.family AND n.set_name = e.set_name
		AND n.entry = e.entry) AND (family > ? OR (family = ? AND (set_name > ? OR (set_name = ? AND entry > ?))))
		ORDER BY family, set_name, entry LIMIT ?`, tenant, set, set, string(hooks.OriginLearned), after.Family,
		after.Family, after.Set, after.Set, after.Entry, limit+1)
	if err != nil || len(found) <= limit {
		return found, "", err
	}
	return found[:limit], found[limit-1].Ref.ID(), nil
}

func (v *Versions) query(ctx context.Context, query string, args ...any) ([]hooks.Version, error) {
	rows, err := v.d.DB.QueryContext(ctx, v.d.Q(query), args...)
	if err != nil {
		return nil, storeErr(err)
	}
	defer func() { _ = rows.Close() }()
	found := []hooks.Version{}
	for rows.Next() {
		version, err := scanned(rows)
		if err != nil {
			return nil, err
		}
		found = append(found, version)
	}
	return found, storeErr(rows.Err())
}

func scanned(rows *sql.Rows) (hooks.Version, error) {
	var version hooks.Version
	var body, origin, evidence string
	var lesson, approvedBy, writtenBy, run, kind, digest sql.NullString
	var undo sql.NullInt64
	var at int64
	err := rows.Scan(&version.Ref.Tenant, &version.Ref.Family, &version.Ref.Set, &version.Ref.Entry, &version.Version,
		&body, &origin, &version.Provenance.State, &lesson, &evidence, &approvedBy, &writtenBy, &run, &kind, &digest,
		&undo, &at)
	if err != nil {
		return hooks.Version{}, storeErr(err)
	}
	if err := json.Unmarshal([]byte(evidence), &version.Provenance.Evidence); err != nil {
		return hooks.Version{}, storeErr(err)
	}
	version.Body = json.RawMessage(body)
	version.Provenance.Origin = hooks.Origin(origin)
	version.Provenance.Lesson, version.Provenance.ApprovedBy = lesson.String, approvedBy.String
	version.Provenance.WrittenBy, version.Provenance.Run = writtenBy.String, run.String
	version.SubjectKind, version.SubjectDigest = kind.String, digest.String
	version.UndoOf, version.At = int(undo.Int64), time.Unix(0, at).UTC()
	return version, nil
}

// evidenceText is the evidence as the JSON list the evidence column holds; a list of strings always encodes.
func evidenceText(evidence []string) string {
	if evidence == nil {
		return "null"
	}
	raw, _ := json.Marshal(evidence)
	return string(raw)
}

func nullable(text string) any {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	return text
}

func undoOf(version int) any {
	if version <= 0 {
		return nil
	}
	return version
}
