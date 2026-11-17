package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/store"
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

// ReReadSteps is schema version 7: one planned re-read per knowledge set, beside the knowledge tables. It only adds a
// table, so StepDown takes it away again and a guard that knows version 6 opens the store; a pending re-read is then
// forgotten and the next sync plans it again.
func ReReadSteps() []string {
	return []string{`CREATE TABLE IF NOT EXISTS knowledge_rereads (tenant TEXT NOT NULL, kset TEXT NOT NULL,
		from_model TEXT NOT NULL, to_model TEXT NOT NULL, copy TEXT NOT NULL, PRIMARY KEY (tenant, kset))`}
}

// ReReadDown takes schema version 7 away again.
func ReReadDown() []string {
	return []string{`DROP TABLE IF EXISTS knowledge_rereads`}
}

// ReReadOf gives the planned re-read of a set, if one is planned.
func (k *Knowledge) ReReadOf(ctx context.Context, tenant, set string) (store.ReRead, bool, error) {
	held, found, err := k.reReadIn(ctx, k.s.db, "", tenant, set)
	return held, found, knowledgeErr(err)
}

func (k *Knowledge) reReadIn(ctx context.Context, q rowQuerier, lock, tenant, set string) (store.ReRead, bool, error) {
	held := store.ReRead{Set: set}
	err := q.QueryRowContext(ctx, k.s.q(`SELECT from_model, to_model, copy FROM knowledge_rereads
		WHERE tenant = ? AND kset = ?`+lock), tenant, set).Scan(&held.From, &held.To, &held.Copy)
	if errors.Is(err, sql.ErrNoRows) {
		return store.ReRead{}, false, nil
	}
	return held, err == nil, err
}

// PlanReRead keeps the planned re-read of a set, one row per set: the same plan again is kept as it is, so a sync after
// a restart resumes it, and a plan to another model replaces it and drops the copy read for the one before.
func (k *Knowledge) PlanReRead(ctx context.Context, tenant string, reRead store.ReRead) error {
	return k.s.tx(ctx, true, func(tx *sql.Tx) error {
		held, found, err := k.reReadIn(ctx, tx, k.s.d.ForUpdate, tenant, reRead.Set)
		if err != nil || (found && held == reRead) {
			return writeErr(err)
		}
		if found {
			if err := k.dropSet(ctx, tx, tenant, held.Copy); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, k.s.q(`INSERT INTO knowledge_rereads (tenant, kset, from_model, to_model, copy)
			VALUES (?, ?, ?, ?, ?) ON CONFLICT (tenant, kset) DO UPDATE SET from_model = excluded.from_model,
			to_model = excluded.to_model, copy = excluded.copy`), tenant, reRead.Set, reRead.From, reRead.To, reRead.Copy)
		return writeErr(err)
	})
}

// ForgetReRead drops the planned re-read of a set the set no longer needs, with the copy read for it.
func (k *Knowledge) ForgetReRead(ctx context.Context, tenant, set string) error {
	return k.reReadTx(ctx, tenant, set, func(tx *sql.Tx, held store.ReRead) error {
		return k.dropSet(ctx, tx, tenant, held.Copy)
	})
}

// CompleteReRead switches a set to its re-read copy in one transaction: the old documents, passages and vectors go,
// the copy's take the set's name with its model and sync positions, and the plan row is removed.
func (k *Knowledge) CompleteReRead(ctx context.Context, tenant, set string) error {
	found := false
	err := k.reReadTx(ctx, tenant, set, func(tx *sql.Tx, held store.ReRead) error {
		found = true
		if err := k.dropSet(ctx, tx, tenant, set); err != nil {
			return err
		}
		for _, table := range []string{"knowledge_documents", "knowledge_passages", "knowledge_sets", "knowledge_sync"} {
			_, err := tx.ExecContext(ctx, k.s.q(`UPDATE `+table+` SET kset = ? WHERE tenant = ? AND kset = ?`),
				set, tenant, held.Copy)
			if err != nil {
				return writeErr(err)
			}
		}
		return nil
	})
	if err == nil && !found {
		err = fmt.Errorf("%w: %s", store.ErrNoReRead, set)
	}
	return err
}

// reReadTx runs a change to a set's planned re-read in one transaction holding its row, then removes the row. A set
// with no planned re-read changes nothing.
func (k *Knowledge) reReadTx(ctx context.Context, tenant, set string, change func(*sql.Tx, store.ReRead) error) error {
	changed := false
	err := k.s.tx(ctx, true, func(tx *sql.Tx) error {
		held, found, err := k.reReadIn(ctx, tx, k.s.d.ForUpdate, tenant, set)
		if err != nil || !found {
			return writeErr(err)
		}
		if err := change(tx, held); err != nil {
			return err
		}
		changed = true
		_, err = tx.ExecContext(ctx, k.s.q(`DELETE FROM knowledge_rereads WHERE tenant = ? AND kset = ?`), tenant, set)
		return writeErr(err)
	})
	if err == nil && changed {
		err = k.s.compact()
	}
	return err
}

// dropSet removes every document, passage, vector, pinned model and sync position a set holds.
func (k *Knowledge) dropSet(ctx context.Context, tx *sql.Tx, tenant, set string) error {
	for _, table := range []string{"knowledge_documents", "knowledge_sets", "knowledge_sync"} {
		_, err := tx.ExecContext(ctx, k.s.q(`DELETE FROM `+table+` WHERE tenant = ? AND kset = ?`), tenant, set)
		if err != nil {
			return writeErr(err)
		}
	}
	return nil
}
