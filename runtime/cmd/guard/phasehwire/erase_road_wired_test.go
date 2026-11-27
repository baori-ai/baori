package phasehwire_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/erase"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

// @obligation AC-62 AC-69 AC-107 PI-15
// TestAC62TheRoadsSubjectEraseReachesEveryGuardPartOnceWired serves the wired guard's subject service on its subject
// route and erases Ana through the client the runtime road's erase route uses: the entry versions, learning cases,
// Brain picture and every other guard part are listed on the receipt, and no row of hers is left.
func TestAC62TheRoadsSubjectEraseReachesEveryGuardPartOnceWired(t *testing.T) {
	g := wiredGuard(t)
	g.seedAna(t)
	service := &subjects.Service{Store: g.store, Memory: g.memory, Knowledge: g.know, Parts: g.w.Parts}
	mux := http.NewServeMux()
	mux.Handle("POST /api/subjects/{action}", subjects.Handler(service, func(r *http.Request) (string, bool) {
		return "key:ops", r.Header.Get("Authorization") == "Bearer op-key"
	}))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	target := erase.Target{Scope: erase.ScopeSubject, Subject: erase.Subject{Kind: customer, ID: ana}}
	reached, err := erase.Guard{Base: server.URL, Key: "op-key"}.EraseSubject(context.Background(), target)
	if err != nil || reached.Digest == "" {
		t.Fatalf("the road's subject erase gave %+v (%v)", reached, err)
	}
	listed := map[string]int64{}
	for _, part := range reached.Parts {
		listed[string(part.Part)] = part.Erased
	}
	for _, part := range g.w.Parts {
		if _, ok := listed[erasedName(part.Name())]; !ok {
			t.Fatalf("the receipt does not list the guard part %s: %v", part.Name(), listed)
		}
	}
	for _, table := range []string{"brain_happenings", "entry_versions", "brain_waiting"} {
		if left := g.rows(t, `SELECT COUNT(*) FROM `+table); left != 0 {
			t.Fatalf("%s still holds %d rows after the road's erase", table, left)
		}
	}
}

// erasedName is a part's name as the receipt lists it.
func erasedName(name string) string {
	parts := subjects.ReceiptParts(subjects.Erased{Parts: map[string]int{name: 0}})
	return string(parts[len(parts)-1].Part)
}
