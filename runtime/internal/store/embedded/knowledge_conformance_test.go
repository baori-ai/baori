package embedded_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/knowledge/conformance"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	memorywire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

// knowledgeHarness opens a fresh embedded store per driver, and a restart closes it and opens the same file again.
func knowledgeHarness(t *testing.T) conformance.Harness {
	t.Helper()
	fresh, restart := drivers(t, func(s *embedded.Store) *sqlstore.Knowledge { return s.Knowledge(embedded.Name) })
	return conformance.Harness{
		Fresh:   func() wire.Driver { return fresh() },
		Restart: func(d wire.Driver) wire.Driver { return restart(d.(*sqlstore.Knowledge)) },
	}
}

func TestAC2AC15AC54KnowledgeConformanceDriverChecksOnTheEmbeddedStore(t *testing.T) {
	conformance.Driver(t, knowledgeHarness(t))
}

func TestAC3TheEmbeddedStoreDeclaresWordsOnly(t *testing.T) {
	s := open(t, pathIn(t))
	d := s.Knowledge(embedded.Name)
	if got := d.Declare(); !got.Durable || !got.Abilities.Words || got.Abilities.Meaning {
		t.Fatalf("the embedded store declared %+v", got)
	}
	if s.MeaningOff() != sqlstore.WordsOnly {
		t.Fatalf("the embedded store says meaning is off because %q", s.MeaningOff())
	}
	if _, err := d.SearchMeaning(context.Background(), wire.Search{Tenant: "t", Set: "s"}); err == nil {
		t.Fatalf("a search by meaning on the embedded store answered")
	}
}

func TestAC51AStoreFromBeforeKnowledgeMigratesInPlaceWithItsMemoryRecordsUnchanged(t *testing.T) {
	path := pathIn(t)
	older, err := embedded.OpenAt(context.Background(), path, 2)
	if err != nil {
		t.Fatalf("opening at version 2: %v", err)
	}
	key, body := sealedRecord(t, personal)
	put := memorywire.Put{Key: key, Body: body}
	if _, err := older.Memory(embedded.Name).PutIfVersion(context.Background(), put); err != nil {
		t.Fatalf("put: %v", err)
	}
	before, _, _ := older.Memory(embedded.Name).Get(context.Background(), key)
	if err := older.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	s := open(t, path)
	defer func() { _ = s.Close() }()
	after, found, err := s.Memory(embedded.Name).Get(context.Background(), key)
	if err != nil || !found || !reflect.DeepEqual(before, after) {
		t.Fatalf("the memory record changed across the migration: %+v, %+v (%v)", before, after, err)
	}
	if counted, err := s.Knowledge(embedded.Name).Count(context.Background(), wire.Scope{Tenant: "t"}); err != nil ||
		counted.Documents != 0 {
		t.Fatalf("the knowledge tables after the migration hold %+v (%v)", counted, err)
	}
}
