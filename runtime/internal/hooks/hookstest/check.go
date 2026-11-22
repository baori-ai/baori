package hookstest

import "testing"

// want reports a check that did not hold, carrying on with the rest.
func want(t *testing.T, ok bool, format string, args ...any) {
	t.Helper()
	if !ok {
		t.Errorf("hooks suite: "+format, args...)
	}
}

// must stops the check at an error the rest cannot run past.
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("the hooks call failed: %v", err)
	}
}
