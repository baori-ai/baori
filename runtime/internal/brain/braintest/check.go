package braintest

import "testing"

// want reports a check that did not hold, carrying on with the rest.
func want(t *testing.T, ok bool, format string, args ...any) {
	t.Helper()
	if !ok {
		t.Errorf("brain suite: "+format, args...)
	}
}

// must stops the check at an error the rest cannot run past.
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("the brain call failed: %v", err)
	}
}
