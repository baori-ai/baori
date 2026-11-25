package peers

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

// @obligation AC-94
func TestFailClosedAndLastVerifiedList(t *testing.T) {
	front := &counting{}
	p := newPair(t, front, quiet())
	p.callee.List = newList(t, p.egret, calleeEnv, &MemoryStore{})
	reply, err := p.call(t, "k-1")
	if err != nil || reply.Status != http.StatusServiceUnavailable || front.reached.Load() != 0 {
		t.Fatalf("a callee with no verified list gave %d %s, %v", reply.Status, reply.Body, err)
	}
	if _, err := p.callee.List.Allow(callerEnv, refundEntry); !errors.Is(err, ErrNoList) {
		t.Fatalf("an empty list allowed a call: %v", err)
	}
	p.callee.List = restartedWithEgretDown(t, p)
	reply, err = p.call(t, "k-2")
	if err != nil || reply.Status != http.StatusAccepted || front.reached.Load() != 1 {
		t.Fatalf("the last verified list did not serve the call with Egret down: %d %s, %v", reply.Status, reply.Body, err)
	}
}

// restartedWithEgretDown is a callee that verified a list, kept it on disk, restarted and cannot reach Egret.
func restartedWithEgretDown(t *testing.T, p *pair) *List {
	t.Helper()
	kept := NewFileStore(filepath.Join(t.TempDir(), "calls-list.jws"))
	first := newList(t, p.egret, calleeEnv, kept)
	if err := first.Offer(signDoc(t, p.egret, grantDoc(3, &p.caller.Key.PublicKey, nil)), clock()); err != nil {
		t.Fatal(err)
	}
	restarted := newList(t, p.egret, calleeEnv, kept)
	egretDown := func() (string, error) { return "", errors.New("egret cannot be reached") }
	if err := restarted.Refresh(egretDown, clock()); err == nil {
		t.Fatal("a fetch from a stopped Egret gave no error")
	}
	if restarted.Seq() != 3 {
		t.Fatalf("the restarted callee holds list %d, want the last verified 3", restarted.Seq())
	}
	return restarted
}

type refusal struct {
	name  string
	token string
	want  error
}

func listRefusals(t *testing.T, egretKey *ecdsa.PrivateKey, caller *ecdsa.PublicKey) []refusal {
	t.Helper()
	signed := func(change func(*Document)) string {
		doc := grantDoc(6, caller, nil)
		change(&doc)
		return signDoc(t, egretKey, doc)
	}
	key := func(raw string) func(*Document) {
		return func(d *Document) { d.Entries[0].CallerKey = json.RawMessage(raw) }
	}
	jws, err := signing.SignJWT(egretKey, egretKid, grantDoc(7, caller, nil))
	if err != nil {
		t.Fatal(err)
	}
	return []refusal{
		{"a bad signature", signDoc(t, newKey(t), grantDoc(6, caller, nil)), ErrBadList},
		{"a compact JWS signed by the pinned key", jws, ErrBadList},
		{"another payload type", otherType(t, egretKey, grantDoc(6, caller, nil)), ErrBadList},
		{"an older sequence", signed(func(d *Document) { d.Sequence = 4 }), ErrOlder},
		{"the same sequence", signed(func(d *Document) { d.Sequence = 5 }), ErrOlder},
		{"not an envelope", "not.a.token", ErrBadList},
		{"another issuer", signed(func(d *Document) { d.Issuer = "https://other.example" }), ErrBadList},
		{"another contract", signed(func(d *Document) { d.ContractVersion = "2" }), ErrBadList},
		{"an expired list", signed(func(d *Document) {
			d.Freshness = egret.NewFreshness(clock().Add(-2*time.Hour), time.Hour, 6)
		}), ErrBadList},
		{"a list living past an hour", signed(func(d *Document) {
			d.Freshness = egret.NewFreshness(clock(), 2*time.Hour, 6)
		}), ErrBadList},
		{"a bad caller key", signed(key(`{"kty":"EC"}`)), ErrBadList},
		{"a key that is not json", signed(key(`1`)), ErrBadList},
		{"an RSA caller key", signed(key(`{"kty":"RSA","n":"AQAB","e":"AQAB"}`)), ErrBadList},
		{"no caller", signed(func(d *Document) { d.Entries[0].CallerEnvironment = "" }), ErrBadList},
	}
}

// otherType signs a list with the desired-state payload type, which a calls list never verifies under.
func otherType(t *testing.T, key *ecdsa.PrivateKey, doc Document) string {
	t.Helper()
	signer, err := dsse.NewSigner(egretKid, dsse.SchemeECDSAP256SHA256, key)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := egret.SignDocument(signer, dsse.PayloadTypeC9DesiredState, doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(envelope)
}

// @obligation AC-95
// @obligation AC-42
func TestListRefusals(t *testing.T) {
	egretKey, caller := newKey(t), newKey(t)
	list := newList(t, egretKey, calleeEnv, &MemoryStore{})
	if err := list.Offer(signDoc(t, egretKey, grantDoc(5, &caller.PublicKey, nil)), clock()); err != nil {
		t.Fatal(err)
	}
	for _, c := range listRefusals(t, egretKey, &caller.PublicKey) {
		if err := list.Offer(c.token, clock()); !errors.Is(err, c.want) {
			t.Errorf("%s gave %v, want %v", c.name, err, c.want)
		}
	}
	if list.Seq() != 5 {
		t.Fatalf("a refused list replaced the verified one: %d", list.Seq())
	}
	if _, err := list.Allow(callerEnv, "other/entry"); !errors.Is(err, ErrNotListed) {
		t.Fatalf("an entry off the list gave %v", err)
	}
	if _, found := list.KeyOf("nobody"); found {
		t.Fatal("a key was found for an environment the list does not name")
	}
}

// @obligation AC-98
func TestVerifiedOncePerVersion(t *testing.T) {
	egretKey, caller := newKey(t), newKey(t)
	list := newList(t, egretKey, calleeEnv, &MemoryStore{})
	token := signDoc(t, egretKey, grantDoc(1, &caller.PublicKey, nil))
	for range 100 {
		if err := list.Offer(token, clock()); err != nil {
			t.Fatal(err)
		}
		if _, err := list.Allow(callerEnv, refundEntry); err != nil {
			t.Fatal(err)
		}
	}
	if list.verified != 1 {
		t.Fatalf("one list version was verified %d times", list.verified)
	}
	if err := list.Offer(signDoc(t, egretKey, grantDoc(2, &caller.PublicKey, nil)), clock()); err != nil {
		t.Fatal(err)
	}
	if list.verified != 2 || list.Seq() != 2 {
		t.Fatalf("a new version was verified %d times, seq %d", list.verified, list.Seq())
	}
}

func TestListConfigAndStores(t *testing.T) {
	if _, err := NewList(ListConfig{}); err == nil {
		t.Fatal("a list with no config was built")
	}
	egretKey := newKey(t)
	bad := newList(t, egretKey, calleeEnv, &MemoryStore{Token: "tampered.list.token"})
	if bad.Seq() != 0 {
		t.Fatal("a stored list that does not verify was used")
	}
	folder := t.TempDir()
	missing := NewFileStore(filepath.Join(folder, "none", "calls-list.jws"))
	if token, err := missing.Load(); token != "" || err != nil {
		t.Fatalf("a missing file gave %q, %v", token, err)
	}
	if err := missing.Save("x"); err == nil {
		t.Fatal("saving into a missing folder gave no error")
	}
	list := newList(t, egretKey, calleeEnv, missing)
	if err := list.Offer(signDoc(t, egretKey, grantDoc(1, &newKey(t).PublicKey, nil)), clock()); err == nil {
		t.Fatal("a list that could not be kept gave no error")
	}
	if err := os.Mkdir(filepath.Join(folder, "dir"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := NewFileStore(filepath.Join(folder, "dir")).Load(); err == nil {
		t.Fatal("reading a folder as the list gave no error")
	}
	if err := NewFileStore(filepath.Join(folder, "dir")).Save("x"); err == nil {
		t.Fatal("replacing a folder with the list gave no error")
	}
}

// @obligation AC-95
// TestAKeyOnlyLineNamesTheCalleeKeyAndAdmitsNothing proves the caller reads the callee key from the signed list
// alone: a key-only line with no entries gives the callee key to check its replies against, admits no call from it,
// and an environment the list does not name has no key, so a call to it is refused before it is sent.
func TestAKeyOnlyLineNamesTheCalleeKeyAndAdmitsNothing(t *testing.T) {
	egretKey, caller, callee := newKey(t), newKey(t), newKey(t)
	list := newList(t, egretKey, callerEnv, &MemoryStore{})
	if err := list.Offer(signDoc(t, egretKey, grantDoc(1, &caller.PublicKey, &callee.PublicKey)), clock()); err != nil {
		t.Fatal(err)
	}
	if key, found := list.KeyOf(calleeEnv); !found || !key.Equal(&callee.PublicKey) {
		t.Fatal("the key-only line did not name the callee key")
	}
	if _, err := list.Allow(calleeEnv, refundEntry); !errors.Is(err, ErrNotListed) {
		t.Fatalf("a key-only line admitted a call: %v", err)
	}
	c := &Caller{Environment: callerEnv, Key: caller, Clock: clock, Nonce: nonces(), PeerKey: list.KeyOf}
	_, err := c.Call(context.Background(), Peer{Environment: "unknown", Address: "https://unknown.example"},
		refundEntry, []byte(`{}`), "k-1")
	if !errors.Is(err, ErrNoPeer) {
		t.Fatalf("a call to a callee the list names no key for gave %v", err)
	}
}

// @obligation AC-93
// TestMayCallIsTheCallersOwnCheck proves the caller reads the same signed list before a call leaves: with no list every
// call is refused, and with one only the entries listed for this runtime as caller of that callee may be called.
func TestMayCallIsTheCallersOwnCheck(t *testing.T) {
	document, callerKey := newKey(t), newKey(t)
	list := newList(t, document, callerEnv, &MemoryStore{})
	if err := list.MayCall(calleeEnv, refundEntry); !errors.Is(err, ErrNoList) {
		t.Fatalf("no list gave %v", err)
	}
	if err := list.Offer(signDoc(t, document, grantDoc(1, &callerKey.PublicKey, nil)), clock()); err != nil {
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

// @obligation AC-45
// TestAKeptListOlderThanAnHourServesAfterARestart proves one rule on both paths: a list is window-checked when it is
// accepted and not at use, so a runtime restarted with a kept list issued more than an hour ago, its one-hour lifetime
// long past, serves listed calls exactly as a running one does. A new list past its window is still refused with
// document-window, a list at or below the held sequence is still refused, and a kept list under another key is left
// out.
func TestAKeptListOlderThanAnHourServesAfterARestart(t *testing.T) {
	egretKey, caller := newKey(t), newKey(t)
	issued := clock().Add(-3 * time.Hour)
	old := grantDoc(2, &caller.PublicKey, nil)
	old.Freshness = egret.NewFreshness(issued, time.Hour, 2)
	kept := &MemoryStore{Token: signDoc(t, egretKey, old)}
	restarted := newList(t, egretKey, calleeEnv, kept)
	if restarted.Seq() != 2 {
		t.Fatalf("a kept list issued three hours ago held %d after a restart, want 2", restarted.Seq())
	}
	if key, err := restarted.Allow(callerEnv, refundEntry); err != nil || !key.Equal(&caller.PublicKey) {
		t.Fatalf("a listed call after the restart gave %v", err)
	}
	if _, err := restarted.Allow("stranger", refundEntry); !errors.Is(err, ErrNotListed) {
		t.Fatalf("an unlisted call after the restart gave %v", err)
	}
	newListsAfterARestart(t, restarted, egretKey, caller, issued)

	other := newList(t, newKey(t), calleeEnv, &MemoryStore{Token: signDoc(t, egretKey, old)})
	if _, err := other.Allow(callerEnv, refundEntry); !errors.Is(err, ErrNoList) {
		t.Fatalf("a kept list under another key served a call: %v", err)
	}
}

// newListsAfterARestart offers new lists to a restarted list holding sequence 2: one past its window is refused with
// document-window, one at the held sequence is refused as older, and a newer one within its window is taken.
func newListsAfterARestart(t *testing.T, restarted *List, egretKey, caller *ecdsa.PrivateKey, issued time.Time) {
	t.Helper()
	late := grantDoc(3, &caller.PublicKey, nil)
	late.Freshness = egret.NewFreshness(issued, time.Hour, 3)
	err := restarted.Offer(signDoc(t, egretKey, late), clock())
	if !errors.Is(err, ErrBadList) || !errors.Is(err, egret.ErrWindow) || restarted.Seq() != 2 {
		t.Fatalf("a new list past its window gave %v and held %d, want document-window and 2", err, restarted.Seq())
	}
	same := grantDoc(2, &caller.PublicKey, nil)
	if err := restarted.Offer(signDoc(t, egretKey, same), clock()); !errors.Is(err, ErrOlder) {
		t.Fatalf("a new list at the held sequence gave %v, want ErrOlder", err)
	}
	if err := restarted.Offer(signDoc(t, egretKey, grantDoc(3, &caller.PublicKey, nil)), clock()); err != nil {
		t.Fatalf("a newer list within its window was refused: %v", err)
	}
}
