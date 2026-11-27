package runlog

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// @obligation AC-28 EF-17
// TestEF17AC28ProductionReadsTakeAStrictPresenceKeyUnderASchemaValidPolicy proves production, which the trust policy
// never lists among its environments, is read by a strict presence key, and a test key or a strict key without
// presence is refused with run-log-not-allowed.
func TestEF17AC28ProductionReadsTakeAStrictPresenceKeyUnderASchemaValidPolicy(t *testing.T) {
	store, clock := newStore(t)
	record(t, writerFor(store, envProd), "run-9", start, Step{Step: "s", TraceID: traceA, At: start, Answer: "body"})
	strict, test := newKey(t, chain.ScopeStrict), newKey(t, chain.ScopeTest)
	absent := newKey(t, chain.ScopeStrict)
	absent.entry.Presence = false
	handler := NewReadHandler(ReadOptions{
		Store: store, Policies: policyOf(t, strict, test, absent), Audit: &chain.AuditLog{W: &bytes.Buffer{}},
		Now: clock.Now, Limiter: roomy(clock.Now),
	})
	post(t, handler, envProd, dsse.BundleMediaType, bundleOf(t, strict, readClaims(envProd, nonceA, start))).
		is(t, http.StatusOK, "")
	post(t, handler, envProd, dsse.BundleMediaType, bundleOf(t, test, readClaims(envProd, nonceA+"t", start))).
		is(t, http.StatusForbidden, chain.CodeRunLogNotAllowed)
	post(t, handler, envProd, dsse.BundleMediaType, bundleOf(t, absent, readClaims(envProd, nonceA+"a", start))).
		is(t, http.StatusForbidden, chain.CodeRunLogNotAllowed)
}
