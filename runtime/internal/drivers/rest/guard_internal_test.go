package rest

import (
	"net/url"
	"testing"
	"time"
)

func TestOutsideATestRunAnyHostIsReached(t *testing.T) {
	client := &Client{Provider: "Azure", Base: "https://management.azure.com"}
	if err := client.guardIn(false); err != nil {
		t.Fatalf("got %v, want no refusal outside a test run", err)
	}
}

func TestFullJitterDrawsFromZeroToTheCap(t *testing.T) {
	for range 50 {
		if got := full(time.Second); got < 0 || got > time.Second {
			t.Fatalf("drew %v, want 0 to 1s", got)
		}
	}
	if filled := (Retry{}).filled(); filled.Attempts != DefaultAttempts || filled.Jitter == nil {
		t.Fatalf("got %+v, want the defaults", filled)
	}
}

func TestAnUnreadableAddressNamesNoHost(t *testing.T) {
	if got := hostOf(nil); got != "an unreadable host" {
		t.Fatalf("got %q", got)
	}
	if got := hostOf(&url.URL{Host: "h"}); got != "h" {
		t.Fatalf("got %q", got)
	}
}
