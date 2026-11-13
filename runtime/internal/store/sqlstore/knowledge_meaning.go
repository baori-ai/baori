package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

// Vectors is how a dialect names the vector column's type and its cosine distance operator.
type Vectors struct {
	Type     string
	Distance string
}

// Meaning turns on search by meaning for a dialect: Enable runs once at open and gives the vector names, or an error
// whose sentence says why search by meaning is off.
type Meaning struct {
	Enable func(ctx context.Context, db *sql.DB) (Vectors, error)
}

// WordsOnly is why an embedded store never searches by meaning.
const WordsOnly = "the embedded store searches by words only; search by meaning needs the Postgres store with the " +
	"vector extension"

// ErrMixedVectors refuses vectors that do not fit the passages they go with or the vectors a set already holds.
var ErrMixedVectors = errors.New("the vectors do not fit")

// enableMeaning makes the vector table when the dialect can, and otherwise records why search by meaning is off.
func (s *Store) enableMeaning(ctx context.Context) {
	if s.d.Meaning == nil {
		s.meaningOff = WordsOnly
		return
	}
	vectors, err := s.d.Meaning.Enable(ctx, s.db)
	if err == nil {
		_, err = s.db.ExecContext(ctx, strings.Replace(`CREATE TABLE IF NOT EXISTS knowledge_vectors (
			passage_id BIGINT PRIMARY KEY REFERENCES knowledge_passages (id) ON DELETE CASCADE,
			dims INTEGER NOT NULL, embedding {type} NOT NULL)`, "{type}", vectors.Type, 1))
	}
	if err != nil {
		s.meaningOff = err.Error()
		return
	}
	s.vectors = &vectors
}

// MeaningOff says why this store does not search by meaning, or nothing when it does.
func (s *Store) MeaningOff() string {
	return s.meaningOff
}

// vectorText writes a vector the way the vector type reads it, so it travels as a bound text parameter.
func vectorText(vector []float64) string {
	parts := make([]string, len(vector))
	for at, value := range vector {
		parts[at] = strconv.FormatFloat(value, 'g', -1, 64)
	}
	return "[" + strings.Join(parts, ",") + "]"
}

// checkVectors refuses vectors that are not one per passage of one dimension, or of another dimension than the set
// already holds, so vectors of two models never mix in one set.
func (k *Knowledge) checkVectors(ctx context.Context, tx *sql.Tx, tenant string, document wire.Document) (int, error) {
	if len(document.Vectors) != len(document.Passages) {
		return 0, fmt.Errorf("%w: %d vectors for %d passages", ErrMixedVectors, len(document.Vectors),
			len(document.Passages))
	}
	dims := len(document.Vectors[0])
	for _, vector := range document.Vectors {
		if len(vector) != dims || dims == 0 {
			return 0, fmt.Errorf("%w: the vectors of one document differ in dimension", ErrMixedVectors)
		}
	}
	var held int
	err := tx.QueryRowContext(ctx, k.s.q(`SELECT v.dims FROM knowledge_vectors v
		JOIN knowledge_passages p ON p.id = v.passage_id WHERE p.tenant = ? AND p.kset = ? LIMIT 1`),
		tenant, document.Set).Scan(&held)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, writeErr(err)
	}
	if held != 0 && held != dims {
		return 0, fmt.Errorf("%w: the set holds vectors of %d dimensions, not %d", ErrMixedVectors, held, dims)
	}
	return dims, nil
}

// keepVector stores one passage's vector beside it.
func (k *Knowledge) keepVector(ctx context.Context, tx *sql.Tx, passage int64, vector []float64) error {
	_, err := tx.ExecContext(ctx, k.s.q(`INSERT INTO knowledge_vectors (passage_id, dims, embedding)
		VALUES (?, ?, CAST(? AS `+k.s.vectors.Type+`))`), passage, len(vector), vectorText(vector))
	return writeErr(err)
}

// SearchMeaning gives the passages of a set nearest the asked vector, nearest first, each scored by its cosine
// similarity, among vectors of the asked dimension only. A vector of another model than the set holds is refused.
func (k *Knowledge) SearchMeaning(ctx context.Context, search wire.Search) ([]wire.Passage, error) {
	if k.s.vectors == nil {
		return nil, ErrNoMeaning
	}
	if len(search.Vector) == 0 {
		return nil, nil
	}
	held, err := k.HeldModel(ctx, search.Tenant, search.Set)
	if err == nil {
		err = otherModel(search.Set, held, search.Model)
	}
	if err != nil {
		return nil, err
	}
	asked := vectorText(search.Vector)
	distance := `v.embedding ` + k.s.vectors.Distance + ` CAST(? AS ` + k.s.vectors.Type + `)`
	rows, err := k.s.db.QueryContext(ctx, k.s.q(`SELECT p.body, 1 - (`+distance+`) FROM knowledge_vectors v
		JOIN knowledge_passages p ON p.id = v.passage_id JOIN knowledge_documents d ON d.id = p.document_id
		WHERE p.tenant = ? AND p.kset = ? AND v.dims = ? AND (CAST(? AS TEXT) = '' OR (d.kind = ? AND d.digest = ?))
		ORDER BY `+distance+`, p.id LIMIT ?`), asked, search.Tenant, search.Set, len(search.Vector),
		search.SubjectDigest, search.SubjectKind, search.SubjectDigest, asked, Limit(search.Limit))
	if err != nil {
		return nil, knowledgeErr(err)
	}
	defer func() { _ = rows.Close() }()
	var found []wire.Passage
	for rows.Next() {
		var body string
		var score float64
		var passage wire.Passage
		if err := rows.Scan(&body, &score); err != nil {
			return nil, knowledgeErr(err)
		}
		if err := decode(body, &passage); err != nil {
			return nil, err
		}
		passage.Score = &score
		found = append(found, passage)
	}
	return found, knowledgeErr(rows.Err())
}
