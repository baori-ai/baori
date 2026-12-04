package server_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/signing"
)

// refusedLines are the log lines of refused deliveries.
func refusedLines(logged string) []string {
	return slices.DeleteFunc(strings.Split(logged, "\n"), func(line string) bool {
		return !strings.Contains(line, "a webhook delivery was refused")
	})
}

// @obligation AC-3
// TestAC3ARefusedDeliveryLogLineHoldsNoHeaderValue proves the CodeQL clear-text logging finding on refuseDelivery
// stays closed: a refused delivery carrying a signature, a timestamp, a delivery id, a Baori-Deliver-To address, an
// authorization key and a cookie is logged with its source and a fixed reason, and no header value reaches the line.
func TestAC3ARefusedDeliveryLogLineHoldsNoHeaderValue(t *testing.T) {
	h := newHookSite(t)
	values := map[string]string{
		signing.DefaultSignatureHeader: "sig-value-5f1c9a",
		signing.DefaultTimestampHeader: "stamp-value-77ab01",
		hookIDName:                     "delivery-value-3e2d",
		"Baori-Deliver-To":             "deliver-value-9a8b",
		"Proxy-Authorization":          "Bearer key-value-4c4c",
		"Cookie":                       "session=cookie-value-1d1d",
	}
	got := h.post(hookPath, ticketInput(), values)
	expect(t, "a delivery with a forged signature", got.status, http.StatusUnauthorized)
	lines := refusedLines(h.log.String())
	if len(lines) != 1 || !strings.Contains(lines[0], `reason="signature not verified"`) {
		t.Fatalf("want one refusal line with the fixed reason, got %q", lines)
	}
	for name, value := range values {
		for _, part := range strings.FieldsFunc(value, func(r rune) bool { return r == ' ' || r == '=' }) {
			if len(part) > 6 && strings.Contains(lines[0], part) {
				t.Errorf("the refusal line holds the %s value: %s", name, lines[0])
			}
		}
	}
}
