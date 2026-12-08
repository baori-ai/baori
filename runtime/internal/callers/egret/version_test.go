package egret_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/callers/egret"
	baoriegret "github.com/baori-ai/baori/runtime/internal/egret"
)

// editing is the network between the connector and Egret with a hand in the middle: it reads the signature the call
// carries, lets the test change it, and passes the call on.
type editing struct {
	next http.RoundTripper
	edit func(*baoriegret.Signature)
	seen baoriegret.Signature
}

func (e *editing) RoundTrip(r *http.Request) (*http.Response, error) {
	var sig baoriegret.Signature
	_ = json.Unmarshal([]byte(r.Header.Get(egret.HeaderSignature)), &sig)
	e.seen = sig
	if e.edit != nil {
		e.edit(&sig)
		changed, _ := json.Marshal(sig)
		r.Header.Set(egret.HeaderSignature, string(changed))
	}
	return e.next.RoundTrip(r)
}

func (w *world) issuerOver(network http.RoundTripper) *egret.Issuer {
	return egret.New(egret.Options{
		Console: consoleConfig(), Keys: w.egret.keys, Key: w.issuerKey(w.t), Network: network, Now: w.clock.Now,
		Snapshot: func() string { return "5" }, Holder: w.gate,
	})
}

// @obligation AC-39
func TestAC39TheExchangeCarriesTheSuiteTheConnectorSpeaks(t *testing.T) {
	w := newWorld(t)
	hand := &editing{next: w.egret}
	started, code := w.attempt(t)
	if _, err := w.issuerOver(hand).Exchange(t.Context(), code, started); err != nil {
		t.Fatalf("an exchange on the same suite was refused: %v", err)
	}
	if hand.seen.Suite != baoriegret.Suite() || hand.seen.KeyID == "" {
		t.Fatalf("the exchange carried suite %q and key %q", hand.seen.Suite, hand.seen.KeyID)
	}
}

// @obligation AC-40
// TestAC40AnExchangeFromANewerConnectorIsTakenOnTheOlderVersion proves the receiving side: a request signed at a newer
// suite is built by the sender itself, and the verifier in the stand-in agrees on the older version for any version at
// or above its floor.
func TestAC40AnExchangeFromANewerConnectorIsTakenOnTheOlderVersion(t *testing.T) {
	w := newWorld(t)
	started, code := w.attempt(t)
	newer := &editing{next: w.egret}
	issuer := w.issuerOver(newer)
	key := w.issuerKey(t)
	sig, err := baoriegret.SignRequest(key, "2099.1", http.MethodPost, "/token", []byte(`{}`), w.clock.Now(), "n-40")
	if err != nil {
		t.Fatal(err)
	}
	agreed, err := baoriegret.VerifyRequest(keySet{key.Public()}, sig, []byte(`{}`), w.clock.Now(), nil)
	if err != nil || agreed.String() != baoriegret.Suite() {
		t.Fatalf("a newer suite agreed on %v, %v; want %s", agreed, err, baoriegret.Suite())
	}
	if _, err := issuer.Exchange(t.Context(), code, started); err != nil {
		t.Fatalf("the exchange was refused: %v", err)
	}
}

// @obligation AC-41
func TestAC41AnExchangeBelowTheFloorOrWithNoSuiteIsRefused(t *testing.T) {
	w := newWorld(t)
	for _, old := range []string{"2000.1", ""} {
		started, code := w.attempt(t)
		hand := &editing{next: w.egret, edit: func(s *baoriegret.Signature) { s.Suite = old }}
		_, err := w.issuerOver(hand).Exchange(t.Context(), code, started)
		refusedWith(t, err, egret.CodeExchange)
	}
}

// @obligation AC-42
func TestAC42ChangingTheSuiteOfAnExchangeInTransitBreaksTheSignature(t *testing.T) {
	w := newWorld(t)
	started, code := w.attempt(t)
	hand := &editing{next: w.egret, edit: func(s *baoriegret.Signature) { s.Suite = "2099.1" }}
	_, err := w.issuerOver(hand).Exchange(t.Context(), code, started)
	refusedWith(t, err, egret.CodeExchange)
}
