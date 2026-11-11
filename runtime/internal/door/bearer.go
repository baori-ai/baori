package door

import "strings"

// The headers a repeatable call is named and answered with.
const (
	IdempotencyKey = "Idempotency-Key"
	Replayed       = "Idempotent-Replayed"
)

// Bearer reads the key from an Authorization header value, the only place a key is taken from. The scheme is matched
// without regard to case, as HTTP says.
func Bearer(authorization string) string {
	scheme, value, found := strings.Cut(strings.TrimSpace(authorization), " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(value)
}

// OperatorOnly says whether a path is one a key without operator never passes.
func OperatorOnly(path string) bool {
	return path == "/api/reload" || path == "/api/workers"
}
