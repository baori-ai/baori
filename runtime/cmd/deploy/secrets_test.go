package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

// @obligation AC-59
// @obligation AC-1 EF-04
func TestDeployNeverShowsASecret(t *testing.T) {
	t.Setenv("BAORI_TEST_SECRET", secretValue)
	b := newBench(t)
	key := b.key()
	signed := b.pinOf(t, b.trusted, 1)
	hidden := []string{
		secretValue, string(b.trusted.PublicPEM(t)), string(signed.Runtime.Signature),
		string(signed.Runtime.Payload), base64.StdEncoding.EncodeToString(signed.Runtime.Signature),
	}
	for _, pin := range []Pin{signed, b.pinOf(t, b.other, 2)} {
		b.pin(t, pin)
		for _, args := range [][]string{append(key, policyFlag, drivertest.Digest(50)), append(key, estimate)} {
			_, _, seen := b.run(t, b.args(args...))
			hiddenFrom(t, seen, hidden)
		}
	}
	for _, given := range b.engine.given {
		if len(given) != 1 || given[TrustPolicyKey] != drivertest.Digest(50) {
			t.Errorf("the runtime was given %v, want only the policy digest", given)
		}
	}
	state, err := os.ReadFile(filepath.Join(b.dir, "state.json"))
	if err != nil || bytes.Contains(state, []byte(secretValue)) {
		t.Errorf("the deploy state holds a secret value (%v)", err)
	}
}

func hiddenFrom(t *testing.T, seen string, hidden []string) {
	t.Helper()
	for _, secret := range hidden {
		if strings.Contains(seen, secret) {
			t.Errorf("a secret, key or signature reached the output: %q", seen)
		}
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
	pin := b.pinOf(t, b.trusted, 1)
	pin.Runtime.Signature = []byte(`{"messageSignature":{}}`)
	b.pin(t, pin)
	result, code, _ := b.run(t, b.args(b.key()...))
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
