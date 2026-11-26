package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
)

// @obligation AC-59
func TestDeployNeverShowsASecret(t *testing.T) {
	t.Setenv("BAORI_TEST_SECRET", secretValue)
	b := newBench(t)
	key := []string{keyFlag, filepath.Join(b.dir, "cosign.pub")}
	runs := [][]string{
		append(key, b.signed(t, b.trusted, 1)...), append(key, b.signed(t, b.other, 2)...),
		append(key, estimate),
	}
	for _, args := range runs {
		if _, _, seen := b.run(t, b.args(args...)); strings.Contains(seen, secretValue) {
			t.Errorf("a secret value reached the output of %v: %q", args, seen)
		}
	}
	state, err := os.ReadFile(filepath.Join(b.dir, "state.json"))
	if err != nil || bytes.Contains(state, []byte(secretValue)) {
		t.Errorf("the deploy state holds a secret value (%v)", err)
	}
}

func TestAnUnnamedFailureStillNamesAStep(t *testing.T) {
	var out bytes.Buffer
	if code := failed(&out, errors.New("lost")); code != exitRefused || !strings.Contains(out.String(), CodeFailed) {
		t.Errorf("an unnamed failure printed %q", out.String())
	}
	if got := refuse(StepDeploy, CodeFailed, rerun, errors.New("lost")).Error(); got != "lost" {
		t.Errorf("a refusal reads %q", got)
	}
}

// @obligation AC-33
// Covers AC-33
func TestAC33ASignatureThatIsNoBundleAndNoSignatureIsNamedUnreadableNotAWrongKey(t *testing.T) {
	b := newBench(t)
	good := b.signed(t, b.trusted, 1)
	args := append([]string{keyFlag, filepath.Join(b.dir, "cosign.pub")}, good[:4]...)
	args = append(args, "--signature", b.file(t, "unreadable", []byte(`{"messageSignature":{}}`)))
	result, code, _ := b.run(t, b.args(args...))
	if code != exitRefused || result.Code != CodeSignatureUnreadable || result.Step != StepImage {
		t.Fatalf("got %d %+v, want refused at the image step with %s", code, result, CodeSignatureUnreadable)
	}
}

// @obligation AC-38
// Covers AC-38
func TestAC38AnAWSEstimateLineSaysUSEast1ListPricesAndShowsTwoDecimals(t *testing.T) {
	out := estimateOf(drivers.Estimate{
		Label: drivers.EstimateLabel, Currency: "USD", Monthly: 3.6,
		Basis: []string{"x86 Lambda list prices in us-east-1 on 21 November 2026"},
	})
	want := "estimate: 3.60 USD a month; x86 Lambda list prices in us-east-1 on 21 November 2026 (estimate)"
	if out.Line != want || out.Monthly != 3.6 {
		t.Fatalf("the estimate prints %q with %v", out.Line, out.Monthly)
	}
	labelledEverywhere(t, out.Line)
	if bare := estimateOf(drivers.Estimate{Label: drivers.EstimateLabel, Currency: "USD"}); bare.Line !=
		"estimate: 0.00 USD a month (estimate)" {
		t.Fatalf("an estimate with no basis prints %q", bare.Line)
	}
}
