package contract

import "time"

// CodeGateRequestExpired refuses a gate request whose window is past, too long or no window at all.
const CodeGateRequestExpired = "gate-request-expired"

// GateRequestLives is the longest a gate request may live.
const GateRequestLives = 300 * time.Second

// Window gives the two times of a gate request that already passed the writer schema, and false when one is no real
// time or the request lives past GateRequestLives. packages/contract/src/pinning/gate-rules.ts holds the same rule,
// which a JSON Schema cannot say.
func (r GateRequest) Window() (issued, expires time.Time, ok bool) {
	issued, err := time.Parse(time.RFC3339Nano, string(r.IssuedAt))
	if err != nil {
		return time.Time{}, time.Time{}, false
	}
	expires, err = time.Parse(time.RFC3339Nano, string(r.ExpiresAt))
	if err != nil {
		return time.Time{}, time.Time{}, false
	}
	lives := expires.Truncate(time.Millisecond).Sub(issued.Truncate(time.Millisecond))
	return issued, expires, lives > 0 && lives <= GateRequestLives
}
