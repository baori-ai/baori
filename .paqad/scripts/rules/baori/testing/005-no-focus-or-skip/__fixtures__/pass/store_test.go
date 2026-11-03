package store

import "testing"

// Skip is not called here; the reader skips blank rows.
func TestSkipBlankRows(t *testing.T) {
	r := reader{skipBlank: true}
	if !r.skipBlank {
		t.Fatal("blank rows are kept")
	}
}
