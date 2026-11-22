package sqlstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

// Knowledge is the knowledge driver over the same database: the seven calls of knowledge: 1, every one filtered by
// tenant inside the query. Passages reference their document, so removing a document removes its passages.
type Knowledge struct {
	s    *Store
	name string
}

// Knowledge gives the knowledge driver of this store, declared under the driver name.
func (s *Store) Knowledge(name string) *Knowledge {
	return &Knowledge{s: s, name: name}
}

// Declare says the driver speaks knowledge: 1, keeps its documents across a restart and searches by words, and by
// meaning when its store keeps vectors.
func (k *Knowledge) Declare() wire.Declaration {
	return wire.Declaration{
		Knowledge: wire.Version, Driver: k.name, Durable: true,
		Abilities: wire.Abilities{Words: true, Meaning: k.s.vectors != nil},
	}
}

// StoreDocument keeps a document in one transaction: every passage of an older version of it goes and the new ones
// come in, so a search never sees half of a document.
func (k *Knowledge) StoreDocument(ctx context.Context, tenant string, document wire.Document) (int, int, error) {
	replaced := 0
	err := k.s.tx(ctx, true, func(tx *sql.Tx) error {
		gone, err := k.removeIn(ctx, tx, `tenant = ? AND kset = ? AND source = ? AND document = ?`,
			tenant, document.Set, document.Source, document.Document)
		if err != nil {
			return err
		}
		replaced = gone
		if err := k.pin(ctx, tx, tenant, document); err != nil {
			return err
		}
		return k.insert(ctx, tx, tenant, document)
	})
	if err != nil {
		return 0, 0, err
	}
	return len(document.Passages), replaced, nil
}

func (k *Knowledge) insert(ctx context.Context, tx *sql.Tx, tenant string, document wire.Document) error {
	var id int64
	err := tx.QueryRowContext(ctx, k.s.q(`INSERT INTO knowledge_documents
		(tenant, kset, source, document, version, kind, digest, origin, state, lesson, approved_by, evidence,
		entry_version) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`),
		append([]any{
			tenant, document.Set, document.Source, document.Document, document.Version, document.SubjectKind,
			document.SubjectDigest,
		}, learnedColumns(document.Learning)...)...).Scan(&id)
	if err != nil {
		return writeErr(err)
	}
	vectors := k.s.vectors != nil && len(document.Vectors) > 0
	if vectors {
		if _, err := k.checkVectors(ctx, tx, tenant, document); err != nil {
			return err
		}
	}
	for at, passage := range document.Passages {
		body, err := encode(passage)
		if err != nil {
			return err
		}
		var kept int64
		err = tx.QueryRowContext(ctx, k.s.q(`INSERT INTO knowledge_passages (document_id, tenant, kset, ord, words, body)
			VALUES (?, ?, ?, ?, ?, ?) RETURNING id`), id, tenant, document.Set, at, passage.Address+" "+passage.Text,
			body).Scan(&kept)
		if err != nil {
			return writeErr(err)
		}
		if vectors {
			if err := k.keepVector(ctx, tx, kept, document.Vectors[at]); err != nil {
				return err
			}
		}
	}
	return nil
}

// learnedColumns are the version 14 columns of a document's learning block, every one NULL for a document with none,
// which reads as approved. The evidence is kept as its JSON list; a list of strings always encodes.
func learnedColumns(l *wire.Learning) []any {
	if l == nil {
		return []any{nil, nil, nil, nil, nil, nil}
	}
	evidence, _ := json.Marshal(l.Evidence)
	return []any{l.Origin, l.State, nullText(l.Lesson), nullText(l.ApprovedBy), string(evidence), l.EntryVersion}
}

func nullText(text string) any {
	if text == "" {
		return nil
	}
	return text
}

// removeIn deletes the documents a filter names inside a transaction and says how many passages went with them.
func (k *Knowledge) removeIn(ctx context.Context, tx *sql.Tx, where string, args ...any) (int, error) {
	passages := 0
	err := tx.QueryRowContext(ctx, k.s.q(`SELECT COUNT(*) FROM knowledge_passages WHERE document_id IN
		(SELECT id FROM knowledge_documents WHERE `+where+`)`), args...).Scan(&passages)
	if err != nil {
		return 0, writeErr(err)
	}
	_, err = tx.ExecContext(ctx, k.s.q(`DELETE FROM knowledge_documents WHERE `+where), args...)
	return passages, writeErr(err)
}

// remove deletes the documents a filter names, then compacts so their text leaves the file.
func (k *Knowledge) remove(ctx context.Context, where string, args ...any) (int, error) {
	removed := 0
	err := k.s.tx(ctx, true, func(tx *sql.Tx) error {
		gone, err := k.removeIn(ctx, tx, where, args...)
		removed = gone
		return err
	})
	if err != nil {
		return 0, err
	}
	if removed > 0 {
		err = k.s.compact()
	}
	return removed, err
}

// DeleteDocument removes one document of a scope and says how many passages went with it.
func (k *Knowledge) DeleteDocument(ctx context.Context, scope wire.Scope, document string) (int, error) {
	return k.remove(ctx, scopeFilter+` AND document = ?`, scope.Tenant, scope.Set, scope.Set, scope.Source,
		scope.Source, document)
}

// DeleteSubject removes every document about a subject in its tenant.
func (k *Knowledge) DeleteSubject(ctx context.Context, tenant, subjectKind, subjectDigest string) (int, error) {
	return k.remove(ctx, `tenant = ? AND kind = ? AND digest = ?`, tenant, subjectKind, subjectDigest)
}

// scopeFilter narrows documents to a tenant, and to a set and a source when they are named.
const scopeFilter = `tenant = ? AND (CAST(? AS TEXT) = '' OR kset = ?) AND (CAST(? AS TEXT) = '' OR source = ?)`

// ListDocuments gives the documents of a scope with how many passages each holds.
func (k *Knowledge) ListDocuments(ctx context.Context, scope wire.Scope) ([]wire.DocumentRef, error) {
	rows, err := k.s.db.QueryContext(ctx, k.s.q(`SELECT kset, source, document, version,
		(SELECT COUNT(*) FROM knowledge_passages p WHERE p.document_id = d.id)
		FROM knowledge_documents d WHERE `+scopeFilter+` ORDER BY id`),
		scope.Tenant, scope.Set, scope.Set, scope.Source, scope.Source)
	if err != nil {
		return nil, knowledgeErr(err)
	}
	defer func() { _ = rows.Close() }()
	var refs []wire.DocumentRef
	for rows.Next() {
		var ref wire.DocumentRef
		if err := rows.Scan(&ref.Set, &ref.Source, &ref.Document, &ref.Version, &ref.Passages); err != nil {
			return nil, knowledgeErr(err)
		}
		refs = append(refs, ref)
	}
	return refs, knowledgeErr(rows.Err())
}

// Count says how many documents and passages a scope holds.
func (k *Knowledge) Count(ctx context.Context, scope wire.Scope) (wire.Counted, error) {
	args := []any{scope.Tenant, scope.Set, scope.Set, scope.Source, scope.Source}
	var counted wire.Counted
	err := k.s.db.QueryRowContext(ctx, k.s.q(`SELECT (SELECT COUNT(*) FROM knowledge_documents WHERE `+scopeFilter+`),
		(SELECT COUNT(*) FROM knowledge_passages WHERE document_id IN
		(SELECT id FROM knowledge_documents WHERE `+scopeFilter+`))`), append(args, args...)...).
		Scan(&counted.Documents, &counted.Passages)
	return counted, knowledgeErr(err)
}

func knowledgeErr(err error) error {
	if err != nil {
		return errors.Join(errors.New("reading the knowledge passages"), err)
	}
	return nil
}

// Marker gives the resume marker a connection source of a set was last synced to, empty before its first sync.
func (k *Knowledge) Marker(ctx context.Context, scope wire.Scope) (string, error) {
	var position string
	err := k.s.db.QueryRowContext(ctx, k.s.q(`SELECT position FROM knowledge_sync
		WHERE tenant = ? AND kset = ? AND source = ?`), scope.Tenant, scope.Set, scope.Source).Scan(&position)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return position, knowledgeErr(err)
}

// KeepMarker keeps the resume marker a sync was applied to, with when, for the next sync of the source.
func (k *Knowledge) KeepMarker(ctx context.Context, scope wire.Scope, marker string) error {
	_, err := k.s.db.ExecContext(ctx, k.s.q(`INSERT INTO knowledge_sync (tenant, kset, source, position, synced)
		VALUES (?, ?, ?, ?, ?) ON CONFLICT (tenant, kset, source)
		DO UPDATE SET position = excluded.position, synced = excluded.synced`),
		scope.Tenant, scope.Set, scope.Source, marker, time.Now().UnixMilli())
	return knowledgeErr(err)
}
