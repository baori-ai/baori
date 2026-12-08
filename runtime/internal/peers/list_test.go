package peers

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/cryptojob"
)

// @obligation AC-94 UE-33
func TestFailClosedAndLastVerifiedList(t *testing.T) {
	front := &counting{}
	p := newPair(t, front, quiet())
	calleeKey := single{p.callee.Signer.Public()}
	p.caller.PeerKey = func(string) (cryptojob.PublicKeys, bool) { return calleeKey, true }
	p.list.Close()
	reply, err := p.call(t, "k-1")
	if err != nil || reply.Status != http.StatusServiceUnavailable || front.reached.Load() != 0 {
		t.Fatalf("a callee with no calls gave %d %s, %v", reply.Status, reply.Body, err)
	}
	if _, err := p.callee.List.Allow(callerEnv, refundEntry); !errors.Is(err, ErrNoList) {
		t.Fatalf("a closed list allowed a call: %v", err)
	}
	if err := p.list.Set(grantCalls(p.keys), 2); err != nil {
		t.Fatal(err)
	}
	reply, err = p.call(t, "k-2")
	if err != nil || reply.Status != http.StatusAccepted || front.reached.Load() != 1 {
		t.Fatalf("the calls of the feed did not serve the call: %d %s, %v", reply.Status, reply.Body, err)
	}
}

// @obligation AC-95 UE-33
//
//nolint:gocyclo // one scenario, read top to bottom
func TestSetKeepsOrderAndNamesOnlyListedKeys(t *testing.T) {
	caller := newKey(t)
	keys := ring{callerEnv: caller.Public()}
	list := newList(t, calleeEnv)
	if err := list.Set(grantCalls(keys), 5); err != nil {
		t.Fatal(err)
	}
	if err := list.Set(nil, 4); !errors.Is(err, ErrOlder) {
		t.Fatalf("an older sequence gave %v", err)
	}
	if err := list.Set(grantCalls(keys), 5); err != nil || list.Seq() != 5 {
		t.Fatalf("the same sequence gave %v, held %d", err, list.Seq())
	}
	if _, err := list.Allow(callerEnv, "other/entry"); !errors.Is(err, ErrNotListed) {
		t.Fatalf("an entry off the list gave %v", err)
	}
	if _, err := list.Allow("stranger", refundEntry); !errors.Is(err, ErrNotListed) {
		t.Fatalf("a stranger gave %v", err)
	}
	if _, found := list.KeyOf("nobody"); found {
		t.Fatal("a key was found for an environment the list does not name")
	}
	if key, found := list.KeyOf(callerEnv); !found || !sameKey(key, caller.Public()) {
		t.Fatal("the key the calls name for an environment was not given")
	}
	list.Close()
	if list.Seq() != 5 {
		t.Fatal("a closed list forgot its sequence")
	}
	if err := list.Set(nil, 4); !errors.Is(err, ErrOlder) {
		t.Fatalf("a closed list took an older feed: %v", err)
	}
	if err := list.Set(nil, 6); err != nil {
		t.Fatalf("a closed list refused a newer verified feed: %v", err)
	}
}

// @obligation UE-33
// TestUE33ACallWhoseCallerKeyIsNotAKeyAdmitsNothing proves caller keys come from the person-signed policy alone: a call
// naming a caller_key that is not a P-256 key is dropped, and the caller is admitted by no other key.
func TestUE33ACallWhoseCallerKeyIsNotAKeyAdmitsNothing(t *testing.T) {
	list := newList(t, calleeEnv)
	if err := list.Set(grantCalls(ring{}), 1); err != nil {
		t.Fatal(err)
	}
	if _, err := list.Allow(callerEnv, refundEntry); !errors.Is(err, ErrNotListed) {
		t.Fatalf("a caller with no key in the policy was admitted: %v", err)
	}
	rsa := base64.StdEncoding.EncodeToString([]byte("not der"))
	for _, encoded := range []string{"not base64!", rsa} {
		if _, ok := CallerKey(encoded); ok {
			t.Fatalf("%q read as a caller key", encoded)
		}
	}
}

// @obligation UE-33
func TestListConfig(t *testing.T) {
	if _, err := NewList(ListConfig{}); err == nil {
		t.Fatal("a list with no config was built")
	}
	list, err := NewList(ListConfig{Environment: calleeEnv})
	if err != nil || list.config.Logger == nil {
		t.Fatalf("a list with a default logger gave %v", err)
	}
}

// @obligation UE-33
func TestClosingAnOpenListIsLogged(t *testing.T) {
	var logs bytes.Buffer
	list, err := NewList(ListConfig{
		Environment: calleeEnv, Logger: slog.New(slog.NewTextHandler(&logs, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	list.Close()
	if logs.Len() != 0 {
		t.Fatalf("closing a list that held nothing logged %s", logs.String())
	}
	_ = list.Set(nil, 1)
	list.Close()
	if logs.Len() == 0 {
		t.Fatal("closing an open list was not logged")
	}
}

// @obligation AC-93 UE-33
// TestAKeyOnlyEnvironmentNamesTheCalleeKeyAndAdmitsNothing proves the caller reads the callee key from the callee's own
// call of the policy, which names no entry, admits no call from it, and an environment the calls do not name has no
// key, so a call to it is refused before it is sent.
func TestAKeyOnlyEnvironmentNamesTheCalleeKeyAndAdmitsNothing(t *testing.T) {
	caller, callee := newKey(t), newKey(t)
	list := newList(t, callerEnv)
	if err := list.Set(grantCalls(ring{callerEnv: caller.Public(), calleeEnv: callee.Public()}), 1); err != nil {
		t.Fatal(err)
	}
	if key, found := list.KeyOf(calleeEnv); !found || !sameKey(key, callee.Public()) {
		t.Fatal("the calls did not name the callee key")
	}
	if _, err := list.Allow(calleeEnv, refundEntry); !errors.Is(err, ErrNotListed) {
		t.Fatalf("a callee was admitted as a caller: %v", err)
	}
	c := &Caller{Environment: callerEnv, Key: caller, Clock: clock, Nonce: nonces(), PeerKey: list.KeyOf}
	_, err := c.Call(context.Background(), Peer{Environment: "unknown", Address: "https://unknown.example"},
		refundEntry, []byte(`{}`), "k-1")
	if !errors.Is(err, ErrNoPeer) {
		t.Fatalf("a call to a callee the list names no key for gave %v", err)
	}
}

// @obligation AC-93 UE-33
// TestMayCallIsTheCallersOwnCheck proves the caller reads the same calls before a call leaves: with none every call is
// refused, and with some only the entries listed for this runtime as caller of that callee may be called.
func TestMayCallIsTheCallersOwnCheck(t *testing.T) {
	list := newList(t, callerEnv)
	if err := list.MayCall(calleeEnv, refundEntry); !errors.Is(err, ErrNoList) {
		t.Fatalf("no list gave %v", err)
	}
	if err := list.Set(grantCalls(ring{callerEnv: newKey(t).Public()}), 1); err != nil {
		t.Fatal(err)
	}
	if err := list.MayCall(calleeEnv, "/"+refundEntry+"/"); err != nil {
		t.Fatalf("a listed entry gave %v", err)
	}
	for callee, entry := range map[string]string{calleeEnv: "support/cancel", "other-production": refundEntry} {
		if err := list.MayCall(callee, entry); !errors.Is(err, ErrNotCalling) {
			t.Fatalf("%s %s gave %v", callee, entry, err)
		}
	}
}

// @obligation UE-33
// TestTheListReadsTheFeedBeforeEveryDecision proves calls come only from the policy feed: a feed that gives calls opens
// the list, a closed feed closes it at once, an older feed closes it, and a newer one opens it again.
func TestTheListReadsTheFeedBeforeEveryDecision(t *testing.T) {
	caller := newKey(t)
	calls, sequence, open := grantCalls(ring{callerEnv: caller.Public()}), int64(3), true
	list, err := NewList(ListConfig{
		Environment: calleeEnv,
		Feed:        func() ([]contract.TrustPolicyCallsItem, int64, bool) { return calls, sequence, open },
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := list.Allow(callerEnv, refundEntry); err != nil {
		t.Fatalf("a feed with the call did not open the list: %v", err)
	}
	open = false
	if _, err := list.Allow(callerEnv, refundEntry); !errors.Is(err, ErrNoList) {
		t.Fatalf("a closed feed left the list open: %v", err)
	}
	open = true
	if _, err := list.Allow(callerEnv, refundEntry); err != nil {
		t.Fatalf("a closed list did not take a verified feed again: %v", err)
	}
	sequence = 2
	if err := list.MayCall(calleeEnv, refundEntry); !errors.Is(err, ErrNoList) {
		t.Fatalf("an older feed left the list open: %v", err)
	}
	if _, found := list.KeyOf(callerEnv); found {
		t.Fatal("a closed list gave a key")
	}
}
