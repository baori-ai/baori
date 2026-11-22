package sqlstore_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

const (
	vectorModel = "embed-a"
	vectorSet   = "faq"
	vectorTen   = "t"
)

// sameText is a stand-in vector dialect over SQLite: a vector is kept as its text and its distance to another is 0
// when the two are the same and 1 when they differ, so the shared search by meaning runs with no vector extension.
func sameText() *sqlstore.Meaning {
	return &sqlstore.Meaning{Enable: func(context.Context, *sql.DB) (sqlstore.Vectors, error) {
		return sqlstore.Vectors{Type: "TEXT", Distance: "<>"}, nil
	}}
}

// meaningStore opens the embedded schema on disk again through the shared store with the given vector dialect.
func meaningStore(t *testing.T, meaning *sqlstore.Meaning) *sqlstore.Store {
	t.Helper()
	s, _ := meaningDB(t, meaning)
	return s
}

// meaningDB is meaningStore with the database under it, to break a row from outside.
func meaningDB(t *testing.T, meaning *sqlstore.Meaning) (*sqlstore.Store, *sql.DB) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "baori.db")
	made, err := embedded.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	_ = made.Close()
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(ON)")
	if err != nil {
		t.Fatalf("raw: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	s, err := sqlstore.New(context.Background(), db, "meaning", sqlstore.Dialect{
		Steps: [][]string{{}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}}, Meaning: meaning,
	})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	return s, db
}

func vectorDocument(name string, vectors ...[]float64) wire.Document {
	passages := make([]wire.Passage, len(vectors))
	for at := range vectors {
		passages[at] = wire.Passage{Text: name + " passage", Address: name, Document: name}
	}
	return wire.Document{
		Set: vectorSet, Source: "folder", Document: name, Version: "1", Passages: passages, Vectors: vectors,
		Model: vectorModel,
	}
}

func TestAStoreWithAVectorDialectSearchesByMeaningNearestFirst(t *testing.T) {
	ctx, s := context.Background(), meaningStore(t, sameText())
	k := s.Knowledge("meaning")
	if s.MeaningOff() != "" || !k.Declare().Abilities.Meaning {
		t.Fatalf("meaning is off because %q", s.MeaningOff())
	}
	for _, document := range []wire.Document{
		vectorDocument("returns", []float64{1, 0.5}), vectorDocument("shipping", []float64{0, 1}),
	} {
		if _, _, err := k.StoreDocument(ctx, vectorTen, document); err != nil {
			t.Fatalf("store %s: %v", document.Document, err)
		}
	}
	found, err := k.SearchMeaning(ctx, wire.Search{
		Tenant: vectorTen, Set: vectorSet, Vector: []float64{0, 1}, Model: vectorModel,
	})
	if err != nil || len(found) != 2 || found[0].Document != "shipping" || *found[0].Score != 1 ||
		*found[1].Score != 0 {
		t.Fatalf("the search gave %+v (%v)", found, err)
	}
}

func TestASearchByMeaningWithNoVectorFindsNothingAndUnderAnotherModelIsRefused(t *testing.T) {
	ctx, k := context.Background(), meaningStore(t, sameText()).Knowledge("meaning")
	if _, _, err := k.StoreDocument(ctx, vectorTen, vectorDocument("returns", []float64{1, 0})); err != nil {
		t.Fatalf("store: %v", err)
	}
	none, err := k.SearchMeaning(ctx, wire.Search{Tenant: vectorTen, Set: vectorSet, Model: vectorModel})
	if err != nil || none != nil {
		t.Fatalf("a search with no vector gave %v (%v)", none, err)
	}
	_, err = k.SearchMeaning(ctx, wire.Search{Tenant: vectorTen, Set: vectorSet, Vector: []float64{1}, Model: "b"})
	if !errors.Is(err, sqlstore.ErrMixedVectors) {
		t.Fatalf("a search under another model gave %v", err)
	}
}

func TestVectorsThatDoNotFitTheirPassagesOrTheSetAreRefused(t *testing.T) {
	ctx, k := context.Background(), meaningStore(t, sameText()).Knowledge("meaning")
	if _, _, err := k.StoreDocument(ctx, vectorTen, vectorDocument("held", []float64{1, 0})); err != nil {
		t.Fatalf("store: %v", err)
	}
	fewer := vectorDocument("fewer", []float64{1, 0})
	fewer.Vectors = append(fewer.Vectors, []float64{0, 1})
	uneven := vectorDocument("uneven", []float64{1, 0}, []float64{1})
	empty := vectorDocument("empty", []float64{})
	wider := vectorDocument("wider", []float64{1, 0, 0})
	for _, document := range []wire.Document{fewer, uneven, empty, wider} {
		if _, _, err := k.StoreDocument(ctx, vectorTen, document); !errors.Is(err, sqlstore.ErrMixedVectors) {
			t.Errorf("%s gave %v", document.Document, err)
		}
	}
}

func TestAVectorDialectThatCannotStartLeavesSearchByMeaningOffWithItsReason(t *testing.T) {
	refused := &sqlstore.Meaning{Enable: func(context.Context, *sql.DB) (sqlstore.Vectors, error) {
		return sqlstore.Vectors{}, errors.New("the vector extension is not installed")
	}}
	broken := &sqlstore.Meaning{Enable: func(context.Context, *sql.DB) (sqlstore.Vectors, error) {
		return sqlstore.Vectors{Type: "NOT A TYPE ("}, nil
	}}
	for name, meaning := range map[string]*sqlstore.Meaning{"refused": refused, "broken": broken} {
		s := meaningStore(t, meaning)
		if s.MeaningOff() == "" || s.Knowledge("meaning").Declare().Abilities.Meaning {
			t.Errorf("%s: search by meaning is on", name)
		}
		_, err := s.Knowledge("meaning").SearchMeaning(context.Background(), wire.Search{Vector: []float64{1}})
		if !errors.Is(err, sqlstore.ErrNoMeaning) {
			t.Errorf("%s: a search by meaning gave %v", name, err)
		}
	}
	if !strings.Contains(meaningStore(t, refused).MeaningOff(), "not installed") {
		t.Fatal("the reason meaning is off is not given")
	}
}

func TestASearchByMeaningOverABrokenPassageOrAClosedStoreFails(t *testing.T) {
	ctx := context.Background()
	s, db := meaningDB(t, sameText())
	k := s.Knowledge("meaning")
	if _, _, err := k.StoreDocument(ctx, vectorTen, vectorDocument("a", []float64{1})); err != nil {
		t.Fatalf("store: %v", err)
	}
	search := wire.Search{Tenant: vectorTen, Set: vectorSet, Vector: []float64{1}, Model: vectorModel}
	if _, err := db.ExecContext(ctx, `UPDATE knowledge_passages SET body = 'not json'`); err != nil {
		t.Fatalf("break: %v", err)
	}
	if found, err := k.SearchMeaning(ctx, search); err == nil {
		t.Fatalf("a broken passage gave %v", found)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if _, err := k.SearchMeaning(ctx, search); err == nil {
		t.Fatal("a search on a closed store gave no error")
	}
}
