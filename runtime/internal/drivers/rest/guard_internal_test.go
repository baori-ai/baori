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
	filled := (Retry{}).filled()
	if filled.Attempts != DefaultAttempts || filled.Jitter == nil {
		t.Fatalf("got %+v, want the defaults", filled)
	}
	for range 50 {
		if got := filled.Jitter(time.Second); got < 0 || got > time.Second {
			t.Fatalf("drew %v, want 0 to 1s", got)
		}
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
