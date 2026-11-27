package pages

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// @obligation EF-12
// TestEF12AnUnconfiguredServerShowsNoProduct proves a server that never read BAORI_BRAND shows Baori alone.
func TestEF12AnUnconfiguredServerShowsNoProduct(t *testing.T) {
	shown.Store(nil)
	t.Cleanup(func() { Configure(Options{}) })
	failIf(t, product() != "", "got product %q, want none", product())
}

// @obligation EF-11
// TestEF11FrameOriginFallsBackToTheDefaultLogger proves a missing logger still refuses a bad or empty origin.
func TestEF11FrameOriginFallsBackToTheDefaultLogger(t *testing.T) {
	for _, value := range []string{"", "http://x.example"} {
		origin, ok := FrameOrigin(value, nil)
		failIf(t, ok || origin != "", "got %q %v for %q, want a refusal", origin, ok, value)
	}
}

// @obligation EF-10
// TestEF10APageNamingAMissingScriptIsARefusal proves a script outside pages/static answers a 500 refusal.
func TestEF10APageNamingAMissingScriptIsARefusal(t *testing.T) {
	rec := httptest.NewRecorder()
	Render(rec, http.StatusOK, Page{Title: "Done", Script: "no-such.js"})
	failIf(t, rec.Code != http.StatusInternalServerError, "got status %d, want 500", rec.Code)
}
