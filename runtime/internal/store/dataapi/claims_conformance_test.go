//go:build dockerproofs

package dataapi_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/conformance/claims"
)

// TestAC121TheClaimsSuiteOnTheDataAPI runs the claims suite, the listing of answered approvals (AC-105) included, on
// the Data API, read back on a second handle.
func TestAC121TheClaimsSuiteOnTheDataAPI(t *testing.T) {
	endpoint, admin := emulator(t)
	open := func(t *testing.T, database string) store.Store {
		t.Helper()
		s := openOn(t, endpoint, database)
		t.Cleanup(func() { _ = s.Close() })
		return s
	}
	claims.Run(t, claims.Harness{
		Fresh: func(t *testing.T) store.Store {
			t.Helper()
			return open(t, freshDatabase(t, admin))
		},
		Second: func(t *testing.T, s store.Store) store.Store {
			t.Helper()
			held, _ := s.(openedStore)
			return open(t, held.database)
		},
	})
}
