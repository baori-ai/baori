package egret

import (
	"strings"
	"testing"
)

// identityCase is one observed state change and whether observed-state.json takes it.
type identityCase struct {
	name   string
	change func(*ObservedState)
	ok     bool
}

func withIdentity(origin, name string) func(*ObservedState) {
	return func(o *ObservedState) { o.ServerOrigin, o.ServerName = origin, name }
}

func withProgress(stage, code string) func(*ObservedState) {
	return func(o *ObservedState) {
		o.Progress[0].Stage, o.Progress[0].Code = stage, code
	}
}

func identityCases() []identityCase {
	return []identityCase{
		{
			"origin, port and name",
			withIdentity("https://runtime.acme-shop.example:8443", "runtime.acme-shop.example:8443"), true,
		},
		{"origin alone", withIdentity("https://runtime.acme-shop.example", ""), true},
		{"no identity", withIdentity("", ""), true},
		{"localhost over http", withIdentity("http://localhost:8080", "localhost:8080"), true},
		{"origin with a path", withIdentity("https://runtime.acme-shop.example/baori", "x"), false},
		{"origin with a trailing slash", withIdentity("https://runtime.acme-shop.example/", ""), false},
		{"origin with a query", withIdentity("https://runtime.acme-shop.example?a=1", ""), false},
		{"origin with userinfo", withIdentity("https://user@runtime.acme-shop.example", ""), false},
		{"plain http off localhost", withIdentity("http://runtime.acme-shop.example", ""), false},
		{"origin over 255 characters", withIdentity("https://"+strings.Repeat("a", 250)+".example", ""), false},
		{"name without origin", withIdentity("", "runtime.acme-shop.example"), false},
		{"name with a space", withIdentity("https://runtime.acme-shop.example", "two words"), false},
		{"environments counted", func(o *ObservedState) { o.TrustPolicy.Counts.Environments = 3 }, true},
		{"environments below zero", func(o *ObservedState) { o.TrustPolicy.Counts.Environments = -1 }, false},
		{"failed with its code", withProgress(StageFailed, "desired-old-sequence"), true},
		{"a code on a live release", withProgress("live", "desired-old-sequence"), false},
		{"a failed code that is text", withProgress(StageFailed, "it broke"), false},
	}
}

// @obligation AC-04
// AC-04: ObservedState mirrors observed-state.json: Valid and the schema agree on the server origin and name (an
// origin with a path, query, userinfo, trailing slash or plain http off localhost is refused, and a name never comes
// without its origin), on counts.environments and on the code of a failed release.
func TestAC04ObservedStateIdentityMirrorsTheContract(t *testing.T) {
	compiled := observedSchema(t)
	for _, c := range identityCases() {
		state := roadObserved()
		c.change(&state)
		valid := state.Valid() == nil
		accepted := len(compiled.Validate(asJSONValue(t, state))) == 0
		if valid != c.ok || accepted != c.ok {
			t.Errorf("%s: got Valid %v and the schema %v, want both %v", c.name, valid, accepted, c.ok)
		}
	}
}

// @obligation AC-04
// AC-04: the sample with a server identity reads back through ReadObserved and is valid, and the sample whose origin
// has a path is refused.
func TestAC04ObservedSamplesReadBack(t *testing.T) {
	good, err := ReadObserved(readContract(t, "conformance/samples/observed-state-server-identity.json"))
	if err != nil || good.Valid() != nil || good.ServerOrigin != "https://runtime.acme-shop.example:8443" ||
		good.Progress[1].Code != "desired-old-sequence" {
		t.Fatalf("got %+v, %v, want the identity sample valid", good, err)
	}
	bad, err := ReadObserved(readContract(t, "conformance/samples/fail/observed-state-origin-with-path.json"))
	if err == nil && bad.Valid() == nil {
		t.Fatal("got an origin with a path accepted, want it refused")
	}
}
