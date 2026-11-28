package runlog

import (
	"encoding/json"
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

// signed is a verified read: the request, its exact payload and the key ids that signed it.
type signed struct {
	request contract.RunLogRead
	payload []byte
	keyIDs  []string
}

// unsigned reports whether a bundle carries no signature at all, so it is told apart from a malformed one.
func unsigned(raw []byte) bool { return chain.UnsignedBundle(raw) }

// scopesFor are the key scopes that may read an environment's log, the ones that may release to it.
func scopesFor(policy contract.TrustPolicy, environment string) []string {
	return chain.ScopesFor(policy, environment)
}

// verify checks the bundle's signatures under the keys allowed to release to the environment: a signature that names
// an allowed key and does not hold is run-log-unsigned, no allowed key is run-log-not-allowed.
func verify(bundle []byte, policy contract.TrustPolicy, environment string) ([]byte, []string, string) {
	return chain.VerifyScoped(bundle, policy, environment, string(dsse.PayloadTypeRunLogRead), chain.ScopedRefusals{
		Unsigned: chain.CodeRunLogUnsigned, NotAllowed: chain.CodeRunLogNotAllowed,
	})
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
