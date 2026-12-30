package contract

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestAC55EveryGateRequestSampleGetsTheVerdictOfItsFile reads each operation's pass sample and each fail sample as the
// gate does, by the writer schema and then the window, and holds it to the verdict the TypeScript kit gives.
//
// @obligation AC-55
func TestAC55EveryGateRequestSampleGetsTheVerdictOfItsFile(t *testing.T) {
	checker, err := New(Writer)
	if err != nil {
		t.Fatal(err)
	}
	asked := map[string]bool{}
	for _, side := range []string{passSide, failSide} {
		for _, file := range fixtures(t, gateRequest, side) {
			raw := readFile(t, file)
			if got, want := verdict(t, checker, gateRequest, raw), side == passSide; got != want {
				t.Errorf("%s: accepted=%v, want %v", filepath.Base(file), got, want)
			}
			var request GateRequest
			if side == passSide && json.Unmarshal(raw, &request) == nil {
				asked[request.Operation] = true
			}
		}
	}
	if len(asked) != 11 {
		t.Errorf("the pass samples ask %d operations, want 11: %v", len(asked), asked)
	}
}

// @obligation AC-55
func TestAC55AGateRequestLivesAtMostThreeHundredSeconds(t *testing.T) {
	cases := map[string]bool{
		"2026-12-30T10:05:00Z":     true,
		"2026-12-30T10:05:00.001Z": false,
		"2026-12-30T10:00:00Z":     false,
		"2026-12-30T10:61:00Z":     false,
	}
	for expires, want := range cases {
		request := GateRequest{IssuedAt: "2026-12-30T10:00:00Z", ExpiresAt: UtcTime(expires)}
		issued, until, ok := request.Window()
		if ok != want || ok && !until.After(issued) {
			t.Errorf("%s: ok=%v, want %v (%s to %s)", expires, ok, want, issued, until)
		}
	}
	broken := GateRequest{IssuedAt: "2026-02-30T10:00:00Z", ExpiresAt: "2026-12-30T10:05:00Z"}
	if _, _, ok := broken.Window(); ok {
		t.Error("a day that does not exist was read as a time")
	}
	if GateRequestLives != 300*time.Second || !strings.HasPrefix(CodeGateRequestExpired, "gate-") {
		t.Errorf("the window is %s under %s", GateRequestLives, CodeGateRequestExpired)
	}
}
