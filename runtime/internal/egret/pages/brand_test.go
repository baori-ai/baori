package pages

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// plainFooter is the footer line of Baori alone.
const plainFooter = "Baori by Eliyce"

// footerOf renders a page under a brand setting and gives its footer line and the start log.
func footerOf(t *testing.T, brand string) (string, string) {
	t.Helper()
	var logged bytes.Buffer
	Configure(Options{Brand: brand, Log: slog.New(slog.NewTextHandler(&logged, nil))})
	t.Cleanup(func() { Configure(Options{}) })
	rec := httptest.NewRecorder()
	Render(rec, http.StatusOK, Page{Title: "Go live"})
	body := rec.Body.String()
	_, footer, _ := strings.Cut(body, `<footer class="footer">`)
	_, line, _ := strings.Cut(footer, "<p>")
	line, _, _ = strings.Cut(line, "</p>")
	return line, logged.String()
}

// @obligation EF-12
// @obligation AC-19
// TestEF12TheFooterBrandComesFromTheFixedList proves an unset brand shows "Baori by Eliyce", a linked top-product key
// shows the product name with "Baori by Eliyce", and an unknown value, even HTML, falls back to the default with one
// start log line and is never shown.
func TestEF12TheFooterBrandComesFromTheFixedList(t *testing.T) {
	footer, logged := footerOf(t, "")
	failIf(t, footer != plainFooter || logged != "",
		"got %q and log %q, want Baori by Eliyce alone", footer, logged)
	footer, _ = footerOf(t, "baori")
	failIf(t, footer != plainFooter, "got %q for baori", footer)
	footer, logged = footerOf(t, "egret")
	failIf(t, footer != `<span data-brand>Egret</span> with Baori by Eliyce` ||
		logged != "", "got %q and log %q, want the top product with Baori by Eliyce", footer, logged)
	for _, unknown := range []string{"<b>Acme</b>", "Egret", "acme"} {
		footer, logged = footerOf(t, unknown)
		failIf(t, footer != plainFooter, "%q: got %q", unknown, footer)
		failIf(t, !strings.Contains(logged, "BAORI_BRAND") || strings.Contains(logged, "Acme"),
			"%q: got log %q, want one start line that does not echo the value", unknown, logged)
	}
	for key, name := range brands() {
		failIf(t, strings.ContainsAny(name, "<>&\"'") || len(name) > 60, "brand %q is not plain short text", key)
	}
}
