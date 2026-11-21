package launchgate_test

import (
	"os"
	"regexp"
	"testing"
)

// TestTheLaunchGateProofStaysUnderItsTag guards the proof itself: it must keep the dockerproofs tag, its two named
// tests and their obligations, so the default test run stays hermetic and the launch gate keeps its proof.
func TestTheLaunchGateProofStaysUnderItsTag(t *testing.T) {
	text, err := os.ReadFile("repeat_dockerproofs_test.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`(?m)^//go:build dockerproofs$`,
		`(?m)^// @obligation AC-84\nfunc TestLaunchGateRepeatedEntryCallStartsNoSecondRun\(`,
		`(?m)^// @obligation AC-85\nfunc TestRetryReturnsTheFirstRun\(`,
		`parallel     = 50`,
		`t\.Fatalf\("no Docker or no runtime image`,
	} {
		if !regexp.MustCompile(want).Match(text) {
			t.Errorf("the launch-gate proof lost %s", want)
		}
	}
}
