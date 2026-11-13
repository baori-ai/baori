package conformance

import (
	"os"
	"testing"
)

// PostgresEnv names the server the Postgres store suite runs against.
const PostgresEnv = "BAORI_STORE_POSTGRES_URL"

// PostgresURL gives the url of the server the env names, or reports the test skipped, never passed, when none is named:
// the opt-in pattern of the live model smoke test. The store-postgres CI job names one on every change.
func PostgresURL(t *testing.T) string {
	t.Helper()
	address := os.Getenv(PostgresEnv)
	if address == "" {
		t.Skip("skipped: set " + PostgresEnv + " to a Postgres server url to run the Postgres store conformance suite")
	}
	return address
}

// SkipUnless skips a Postgres check whose server is not as the check needs, saying why.
func SkipUnless(tb testing.TB, ok bool, why string) {
	tb.Helper()
	if !ok {
		tb.Skip("skipped: " + why)
	}
}
