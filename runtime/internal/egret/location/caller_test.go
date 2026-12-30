package location

import (
	"net/http"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// @obligation AC-75
func TestAC75TwoGateKeysOverlapAndARemovedOneIsTrustedNoMore(t *testing.T) {
	r := newOpsRig(t)
	r.options.Egret = r.pins(t, egretKey, egretNext)
	r.start()
	r.send(t, egretKey, r.ask(OpDatabaseWake)).good(t)
	r.send(t, egretNext, r.ask(OpDatabaseWake)).good(t)
	r.options.Egret = r.pins(t, egretNext)
	r.start()
	r.send(t, egretKey, r.ask(OpDatabaseWake)).is(t, http.StatusForbidden, chain.CodeSignerNotTrusted)
	r.send(t, egretNext, r.ask(OpDatabaseWake)).good(t)
	r.options.Egret = r.pins(t)
	r.start()
	for _, operation := range Operations() {
		r.send(t, egretNext, r.ask(operation)).is(t, http.StatusForbidden, chain.CodeSignerNotTrusted)
	}
	r.called(t, callWake, callWake, callWake)
}

// A key that is Egret's gate key and also in the trust policy is trusted as neither, and a policy that cannot be read
// does not keep Egret's own key out.
//
// @obligation AC-75
func TestAC75AGateKeyThePolicyAlsoListsIsTrustedAsNeither(t *testing.T) {
	r := newOpsRig(t)
	r.w.policy.Keys = append(r.w.policy.Keys, r.w.keys[egretKey].entry)
	r.options.Signers = r.w.signers
	r.start()
	r.send(t, egretKey, r.ask(OpDatabaseWake)).is(t, http.StatusForbidden, chain.CodeSignerNotTrusted)
	r.called(t)
	r.options.Signers = nil
	r.start()
	r.send(t, egretKey, r.ask(OpDatabaseWake)).good(t)
	r.send(t, person, r.ask(OpDatabaseWake)).is(t, http.StatusForbidden, chain.CodeSignerNotTrusted)
}

// Egret's gate key opens the operations route alone: the create, attach and deploy routes of the gate refuse it before
// any driver call. The other signed routes are proved over the wired connector.
//
// @obligation AC-77
func TestAC77TheGateKeyOpensNoOtherRouteOfTheGate(t *testing.T) {
	r := newDeployRig(t, nil)
	r.w.keys[egretKey] = newKey(t, egretKey, []string{chain.ScopeStrict}, true)
	body := r.w.bundle(t, egretKey, request(nonce(1)))
	r.rig.send(t, locations+place, body).is(t, http.StatusForbidden, chain.CodeSignerNotTrusted)
	r.rig.send(t, attachPath+staging, body).is(t, http.StatusForbidden, chain.CodeSignerNotTrusted)
	pinned := (&opsRig{w: r.w}).pins(t, egretKey)
	r.base.Signers = pinned.NowhereElse(r.w.signers)
	r.mount()
	r.rig.send(t, locations+place, body).is(t, http.StatusForbidden, chain.CodeSignerNotTrusted)
	r.rig.send(t, attachPath+staging, body).is(t, http.StatusForbidden, chain.CodeSignerNotTrusted)
	r.w.keys[person] = r.w.keys[egretKey]
	r.send(t, stagingPath, r.upload(t, 1, 1)).is(t, http.StatusForbidden, chain.CodeSignerNotTrusted)
	if calls := r.driver.calls(); calls != 0 || len(r.deploy.images) != 0 {
		t.Fatalf("AC-77 the gate key made %d driver calls", calls)
	}
}

func TestThePersonsKeyAsksAsTheTrustPolicySays(t *testing.T) {
	r := newOpsRig(t)
	for _, c := range []struct {
		key, operation, environment string
		production                  bool
		want                        string
	}{
		{tester, OpSleepSet, staging, false, ""},
		{tester, OpSleepSet, qa, false, chain.CodeGateCallerNotAllowed},
		{person, OpSleepSet, "dev", false, chain.CodeGateCallerNotAllowed},
		{strictBot, OpSleepSet, staging, true, chain.CodeLocationNeedsPerson},
		{person, OpRunningRemove, Production, true, ""},
		{strictBot, OpAccessEnd, "", false, ""},
		{tester, OpAccessEnd, "", false, chain.CodeGateCallerNotAllowed},
		{strictBot, OpAccessRestore, "", false, chain.CodeLocationNeedsPerson},
		{person, OpAccessRestore, "", false, ""},
	} {
		who := caller{kind: SignerPerson, by: r.w.signedAs(c.key)}
		if got := who.mayAsk(c.operation, c.environment, c.production); got != c.want {
			t.Errorf("%s asking %s on %q got %q, want %q", c.key, c.operation, c.environment, got, c.want)
		}
	}
}

func TestAKeyThatDoesNotReadIsNeverAGateKey(t *testing.T) {
	if _, err := NewGateKeys(dsse.Key{ID: "k"}); err == nil {
		t.Error("a key with no scheme was pinned")
	}
	if _, err := PolicyKey(contract.TrustPolicyKeysItem{PublicKey: "%"}); err == nil {
		t.Error("a policy key that is not base64 was read")
	}
	if (GateKeys{}).Holds("text") {
		t.Error("a value that is no key is held")
	}
}

// Egret may raise a stop and never release one, and the driver is not asked; a person's key releases it.
//
// @obligation AC-89
func TestAC89EgretsKeyAsksForAReleaseAndIsNotAllowed(t *testing.T) {
	r := newOpsRig(t)
	r.start()
	r.send(t, egretKey, r.ask(OpStopRaise)).good(t)
	r.called(t, callRaise)
	r.send(t, egretKey, r.ask(OpStopRelease)).is(t, http.StatusForbidden, chain.CodeGateCallerNotAllowed)
	r.called(t, callRaise)
	r.send(t, person, r.ask(OpStopRelease)).good(t)
	r.called(t, callRaise, "release baori-env-staging")
}
