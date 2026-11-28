package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// The settings test/deploy-pin.test.ts sets when it runs TestAC12APinFilledByTheToolVerifies on a pin the fill verb
// of scripts/deploy-pin.mjs wrote with a per-test key pair.
const (
	filledPinKey = "BAORI_TEST_FILLED_PIN"
	filledKeyKey = "BAORI_TEST_FILLED_KEY"
)

// @obligation AC-10
func TestAC10APayloadWhoseSignatureDoesNotMatchIsAPinMismatch(t *testing.T) {
	for _, part := range []string{"runtime", "connector"} {
		b := newBench(t)
		pin := b.pinOf(t, b.trusted, 1)
		image := &pin.Runtime
		if part == "connector" {
			image = &pin.Connector
		}
		image.Payload = append([]byte("{ "), image.Payload[1:]...)
		b.pin(t, pin)
		result, code, _ := b.run(t, b.args())
		if code != exitRefused || result.Code != chain.CodeDeployPinMismatch || result.Step != StepPin ||
			result.Recover == "" {
			t.Fatalf("a %s payload whose signature does not match gave %d %+v, want %s and a next step", part, code,
				result, chain.CodeDeployPinMismatch)
		}
		if calls := b.seen(); len(calls) != 0 {
			t.Fatalf("a mismatched %s pin installed %v", part, calls)
		}
	}
}

// @obligation AC-11
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC11AnEmptyReleaseKeyStopsWithKeyUnsetAndInstallsNothing(t *testing.T) {
	if len(bytes.TrimSpace(embeddedReleaseKey)) != 0 {
		t.Fatal("release-key.pub ships a key; it stays empty until the owner fills it before npm publish")
	}
	var shipped Pin
	if err := json.Unmarshal(embeddedPin, &shipped); err != nil || shipped.Runtime.Image != "" ||
		shipped.Connector.Image != "" {
		t.Fatalf("runtime-pin.json ships %+v, %v; it stays empty until the owner fills it", shipped, err)
	}
	b := newBench(t)
	keys := map[string]string{"the embedded key": "", "an empty key file": filepath.Join(b.dir, "empty.pub")}
	for name, key := range keys {
		b.env[PinKeyFileKey] = key
		result, code, _ := b.run(t, b.args())
		if code != exitRefused || result.Code != CodeKeyUnset || result.Step != StepKey || result.Recover == "" {
			t.Fatalf("%s gave %d %+v, want %s", name, code, result, CodeKeyUnset)
		}
	}
	if calls := b.seen(); len(calls) != 0 {
		t.Fatalf("a deploy with no release key installed %v", calls)
	}
}

// @obligation AC-16
func TestAC16AShippedBuildIgnoresThePinAndKeyOverrides(t *testing.T) {
	b := newBench(t)
	allowed := overridesAllowed
	overridesAllowed = func() bool { return false }
	t.Cleanup(func() { overridesAllowed = allowed })
	result, code, logs := b.run(t, b.args())
	if code != exitRefused || result.Code != CodeKeyUnset || result.Override || strings.Contains(logs, overrideLine) {
		t.Fatalf("a shipped build with both overrides set gave %d %+v %q, want the embedded empty key", code,
			result, logs)
	}
	if deployTestTag {
		t.Fatal("this build carries the deploytest tag; a shipped build never does")
	}
	if calls := b.seen(); len(calls) != 0 {
		t.Fatalf("a shipped build installed %v from an override", calls)
	}
}

// @obligation AC-12
// TestAC12APinFilledByTheToolVerifies is run by test/deploy-pin.test.ts on the pin and public key its fill verb wrote.
// Run alone, with neither setting, it fills its own pin the same way the bench does.
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC12APinFilledByTheToolVerifies(t *testing.T) {
	b := newBench(t)
	if path := os.Getenv(filledPinKey); path != "" {
		b.env[PinFileKey], b.env[PinKeyFileKey] = path, os.Getenv(filledKeyKey)
		t.Logf("deploying the pin the fill verb wrote")
	}
	result, code, _ := b.run(t, b.args())
	if code != 0 || !result.OK || result.Digest == "" || result.Connector == "" {
		t.Fatalf("the filled pin gave %d %+v, want both images installed", code, result)
	}
	var pin Pin
	data, err := os.ReadFile(b.env[PinFileKey])
	if err != nil || json.Unmarshal(data, &pin) != nil {
		t.Fatalf("the filled pin is not readable: %v", err)
	}
	changed := bytes.Replace(pin.Runtime.Payload, []byte(`"type"`), []byte(`"Type"`), 1)
	if bytes.Equal(changed, pin.Runtime.Payload) {
		t.Fatal("the filled payload names no type")
	}
	pin.Runtime.Payload = changed
	b.pin(t, pin)
	if result, code, _ := b.run(t, b.args()); code != exitRefused || result.Code != chain.CodeDeployPinMismatch {
		t.Fatalf("one changed byte gave %d %+v, want %s", code, result, chain.CodeDeployPinMismatch)
	}
}
