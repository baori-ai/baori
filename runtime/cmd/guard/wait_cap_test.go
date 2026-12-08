package main

import (
	"strings"
	"testing"
	"time"
)

func TestTD01M75WA7RBAc36TheWaitCapIsTwentyFiveSecondsAndAnOperatorMayRaiseItToSixty(t *testing.T) {
	parsed, err := parseServe(nil)
	if err != nil || parsed.WaitCap != 25*time.Second {
		t.Fatalf("the default wait cap is %v with %v, want 25s", parsed.WaitCap, err)
	}
	if parsed, err := parseServe([]string{"--wait-cap=60s"}); err != nil || parsed.WaitCap != time.Minute {
		t.Errorf("a cap of 60s gave %v with %v", parsed.WaitCap, err)
	}
	for _, flag := range []string{"--wait-cap=61s", "--wait-cap=0s"} {
		if _, err := parseServe([]string{flag}); err == nil || !strings.Contains(err.Error(), "at most 1m0s") {
			t.Errorf("%s gave %v, want the refusal naming the ceiling", flag, err)
		}
	}
}
