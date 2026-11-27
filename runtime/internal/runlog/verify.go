package runlog

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// The time rules of a run-log read, the rollback and pull rule (INV-7): it lives at most requestLife after it was
// issued, and the server allows requestSkew of clock difference either way.
const (
	requestLife = 5 * time.Minute
	requestSkew = 5 * time.Second
)

// productionEnvironment is the one environment the trust policy holds outside its environments map.
const productionEnvironment = "production"

// signed is a verified read: the request, its exact payload and the key ids that signed it.
type signed struct {
	request contract.RunLogRead
	payload []byte
	keyIDs  []string
}

// unsigned reports whether a bundle carries no signature at all, so it is told apart from a malformed one.
func unsigned(raw []byte) bool {
	var bundle struct {
		DSSEEnvelope *struct {
			Signatures []json.RawMessage `json:"signatures"`
		} `json:"dsseEnvelope"`
	}
	return json.Unmarshal(raw, &bundle) == nil && bundle.DSSEEnvelope != nil && len(bundle.DSSEEnvelope.Signatures) == 0
}

// scopesFor are the key scopes that may read an environment's log, the ones that may release to it: strict always,
// test only on an environment the policy marks test. Production is never in the environments map (the schema forbids
// it), so it takes the strict scope alone. Any other environment the policy does not name has none.
func scopesFor(policy contract.TrustPolicy, environment string) []string {
	if environment == productionEnvironment {
		return []string{chain.ScopeStrict}
	}
	rules, named := policy.Environments[environment]
	switch {
	case !named:
		return nil
	case rules.Rules == chain.ScopeTest:
		return []string{chain.ScopeStrict, chain.ScopeTest}
	}
	return []string{chain.ScopeStrict}
}

// verify checks the bundle's signatures under the keys allowed to release to the environment: a signature that names
// an allowed key and does not hold is run-log-unsigned, no allowed key is run-log-not-allowed.
func verify(bundle []byte, policy contract.TrustPolicy, environment string) ([]byte, []string, string) {
	if environment == productionEnvironment {
		policy.Keys = presenceKeys(policy.Keys)
	}
	for _, scope := range scopesFor(policy, environment) {
		keys, err := chain.KeySetOf(policy, scope)
		if err != nil {
			return nil, nil, chain.CodeRunLogNotAllowed
		}
		payload, keyIDs, err := dsse.VerifyBundle(bundle, keys, string(dsse.PayloadTypeRunLogRead))
		var refusal *dsse.Refusal
		switch {
		case err == nil:
			return payload, keyIDs, ""
		case !errors.As(err, &refusal):
			return nil, nil, chain.CodeBadBundle
		case refusal.Code == dsse.CodeChangedBytes:
			return nil, nil, chain.CodeRunLogUnsigned
		case refusal.Code != dsse.CodeWrongKey:
			return nil, nil, chain.CodeBadBundle
		}
	}
	return nil, nil, chain.CodeRunLogNotAllowed
}

// presenceKeys are the keys that need a person present to sign, the only ones that may read production's log.
func presenceKeys(keys []contract.TrustPolicyKeysItem) []contract.TrustPolicyKeysItem {
	held := make([]contract.TrustPolicyKeysItem, 0, len(keys))
	for _, k := range keys {
		if k.Presence {
			held = append(held, k)
		}
	}
	return held
}

// inWindow reports whether a read issued and expiring at these times may still be used at now: it must expire after
// it was issued and at most requestLife later, be issued no more than requestSkew ahead of now, and be read no more
// than requestSkew after it expired. It also gives the time until which its nonce must be held.
func inWindow(issuedAt, expiresAt contract.UtcTime, now time.Time) (time.Time, bool) {
	issued, issuedErr := time.Parse(time.RFC3339Nano, string(issuedAt))
	expires, expiresErr := time.Parse(time.RFC3339Nano, string(expiresAt))
	switch {
	case issuedErr != nil || expiresErr != nil:
		return time.Time{}, false
	case !expires.After(issued) || expires.Sub(issued) > requestLife:
		return time.Time{}, false
	case issued.After(now.Add(requestSkew)) || now.After(expires.Add(requestSkew)):
		return time.Time{}, false
	}
	return expires.Add(requestSkew), true
}

// checker is the writer contract checker the read is validated with, compiled once; checking takes a lock, as the
// compiler behind it is not safe for use by many requests at once.
var (
	checker = sync.OnceValues(func() (*contract.Checker, error) { //nolint:gochecknoglobals // compiled once
		return contract.New(contract.Writer)
	})
	checkerMu sync.Mutex //nolint:gochecknoglobals // guards checker
)

// readOf checks a verified payload against run-log-read.json and decodes it, refusing an unknown field.
func readOf(payload []byte) (contract.RunLogRead, bool) {
	c, err := checker()
	if err != nil {
		return contract.RunLogRead{}, false
	}
	checkerMu.Lock()
	shapeErr := c.CheckBytes("run-log-read", "", payload)
	checkerMu.Unlock()
	if shapeErr != nil {
		return contract.RunLogRead{}, false
	}
	var read contract.RunLogRead
	decoder := json.NewDecoder(strings.NewReader(string(payload)))
	decoder.DisallowUnknownFields()
	return read, decoder.Decode(&read) == nil
}
