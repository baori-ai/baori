package sqlstore_test

import (
	"context"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/knowledge/conformance"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

func TestAC2TheSharedSQLKnowledgeTablesPassTheDriverSuite(t *testing.T) {
	conformance.Driver(t, conformance.Harness{Fresh: func() wire.Driver {
		s := open(t)
		t.Cleanup(func() { _ = s.Close() })
		return s.Knowledge(embedded.Name)
	}})
}

func TestAC54ASearchGivesTheDefaultCandidatesAndNeverMoreThanTheMost(t *testing.T) {
	for asked, want := range map[int]int{0: 20, -3: 20, 7: 7, 100: 100, 101: 100, 5000: 100} {
		if got := sqlstore.Limit(asked); got != want {
			t.Errorf("a limit of %d gave %d, want %d", asked, got, want)
		}
	}
}

func TestAC15TheWordsOfAQuestionAreLettersAndDigitsOnly(t *testing.T) {
	got := sqlstore.Tokens(`Refund' OR "1"="1"; DROP -- é* ` + strings.Repeat("x", 65) + strings.Repeat(" a", 40))
	if strings.Join(got[:5], ",") != "refund,or,1,1,drop" || got[5] != "é" || len(got) != 32 {
		t.Fatalf("the tokens are %q", got)
	}
	s := open(t)
	defer func() { _ = s.Close() }()
	none := wire.Search{Tenant: "t", Set: "s", Words: "'\"*"}
	found, err := s.Knowledge(embedded.Name).SearchWords(context.Background(), none)
	if err != nil || len(found) != 0 {
		t.Fatalf("a search with no words gave %v (%v)", found, err)
	}
}

func TestEveryKnowledgeCallOnAClosedStoreFailsWithAnError(t *testing.T) {
	ctx, k := context.Background(), closed(t).Knowledge(embedded.Name)
	calls := map[string]error{}
	_, _, calls["store"] = k.StoreDocument(ctx, "t", wire.Document{Set: "s", Source: "f", Document: "d"})
	_, calls["delete"] = k.DeleteDocument(ctx, wire.Scope{Tenant: "t"}, "d")
	_, calls["subject"] = k.DeleteSubject(ctx, "t", "customer", "d1")
	_, calls["words"] = k.SearchWords(ctx, wire.Search{Tenant: "t", Set: "s", Words: "refund"})
	_, calls["meaning"] = k.SearchMeaning(ctx, wire.Search{Tenant: "t", Set: "s", Vector: []float64{1}})
	_, calls["list"] = k.ListDocuments(ctx, wire.Scope{Tenant: "t"})
	_, calls["count"] = k.Count(ctx, wire.Scope{Tenant: "t"})
	_, calls["held"] = k.HeldModel(ctx, "t", "s")
	for name, err := range calls {
		if err == nil {
			t.Errorf("knowledge %s on a closed store gave no error", name)
		}
	}
}
