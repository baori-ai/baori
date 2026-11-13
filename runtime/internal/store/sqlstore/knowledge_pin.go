package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

// rowQuerier is a database or a transaction, either of which reads one row.
type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// HeldModel gives the embedding model the vectors of a set were made with while the set holds a document, or nothing
// when it holds none or was never given vectors, so a search under another model is refused (6.11 guard check 12).
func (k *Knowledge) HeldModel(ctx context.Context, tenant, set string) (string, error) {
	model, err := k.heldIn(ctx, k.s.db, tenant, set)
	return model, knowledgeErr(err)
}

func (k *Knowledge) heldIn(ctx context.Context, q rowQuerier, tenant, set string) (string, error) {
	var model string
	err := q.QueryRowContext(ctx, k.s.q(`SELECT s.model FROM knowledge_sets s WHERE s.tenant = ? AND s.kset = ?
		AND EXISTS (SELECT 1 FROM knowledge_documents d WHERE d.tenant = s.tenant AND d.kset = s.kset)`),
		tenant, set).Scan(&model)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return model, err
}

// otherModel refuses an asked embedding model that is not the one the set's vectors were made with.
func otherModel(set, held, asked string) error {
	if held == "" || held == asked {
		return nil
	}
	if asked == "" {
		asked = "no named model"
	}
	return fmt.Errorf("%w: the set %s holds vectors made with %s, not %s; plan a re-read of the set with the new "+
		"model before it is used", ErrMixedVectors, set, held, asked)
}

// pin keeps the model a document's vectors were made with as its set's model, refusing another model while the set
// still holds a document, so vectors of two models never mix in one set.
func (k *Knowledge) pin(ctx context.Context, tx *sql.Tx, tenant string, document wire.Document) error {
	if len(document.Vectors) == 0 {
		return nil
	}
	set, model := document.Set, document.Model
	held, err := k.heldIn(ctx, tx, tenant, set)
	if err != nil {
		return writeErr(err)
	}
	if err := otherModel(set, held, model); err != nil || held != "" || model == "" {
		return err
	}
	_, err = tx.ExecContext(ctx, k.s.q(`INSERT INTO knowledge_sets (tenant, kset, model, dimensions) VALUES (?, ?, ?, ?)
		ON CONFLICT (tenant, kset) DO UPDATE SET model = excluded.model, dimensions = excluded.dimensions`),
		tenant, set, model, len(document.Vectors[0]))
	return writeErr(err)
}
