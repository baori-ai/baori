package dsse_test

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/dsse"
)

func TestBundleFromHeader(t *testing.T) {
	payload := []byte(`{"a":"~~??>>"}`)
	good := base64.RawURLEncoding.EncodeToString(payload)
	tests := []struct {
		name  string
		value string
		max   int
		want  []byte
		bad   bool
	}{
		{"round trip", good, 100, payload, false},
		{"exactly at the cap", good, len(good), payload, false},
		{"over the cap", good, len(good) - 1, nil, true},
		{"empty", "", 100, nil, true},
		{"padded", base64.URLEncoding.EncodeToString([]byte("a")), 100, nil, true},
		{"standard alphabet", "+/+/", 100, nil, true},
		{"not base64", "!!!!", 100, nil, true},
		{"oversized never decoded", strings.Repeat("!", 50), 10, nil, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := dsse.BundleFromHeader(tc.value, tc.max)
			if tc.bad {
				var refusal *dsse.Refusal
				if !errors.As(err, &refusal) || refusal.Code != dsse.CodeMalformedEnvelope {
					t.Fatalf("want a malformed-envelope refusal, got %v", err)
				}
				return
			}
			if err != nil || string(got) != string(tc.want) {
				t.Fatalf("got %q, %v", got, err)
			}
		})
	}
}

// TestHeaderLimitCarriesTheLargestBundle proves the header cap of a bundle limit takes a bundle of exactly that many
// bytes and refuses one byte more.
//
// @obligation AC-48
func TestHeaderLimitCarriesTheLargestBundle(t *testing.T) {
	const most = 1 << 20
	limit := dsse.HeaderLimit(most)
	if _, err := dsse.BundleFromHeader(base64.RawURLEncoding.EncodeToString(make([]byte, most)), limit); err != nil {
		t.Fatalf("a bundle of %d bytes was refused under its own header limit %d: %v", most, limit, err)
	}
	if _, err := dsse.BundleFromHeader(base64.RawURLEncoding.EncodeToString(make([]byte, most+3)), limit); err == nil {
		t.Fatal("a bundle over the limit was taken")
	}
}
