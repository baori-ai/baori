package main

import (
	"os"
	"strings"
	"testing"
)

// @obligation AC-16
// @obligation AC-17
// @obligation AC-21
// TestTheRegistrySigningProofIsPinned pins the layer 2 registry proofs that run under dockerproofs: they push to the
// image-registry service npm run test:dockerproofs brings up at 127.0.0.1:5055, sign and verify by digest offline
// with a key made in the test, and check every refusal through imagesig.
func TestTheRegistrySigningProofIsPinned(t *testing.T) {
	proof, err := os.ReadFile("image_registry_sign_test.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"//go:build dockerproofs", "func TestAPushedImageIsSignedAndVerifiedInTheRegistry(",
		"func TestRegistryRefusesUnsignedTamperedTagOnlyAndWrongKey(", `"BAORI_TEST_IMAGE_REGISTRY"`,
		`"generate-key-pair"`, `"--tlog-upload=false"`, `"--use-signing-config=false"`, "imagesig.CheckImage(",
		"imagesig.ErrUnsigned", "imagesig.ErrDigestMismatch", "imagesig.ErrTagOnly", "imagesig.ErrWrongKey",
	} {
		if !strings.Contains(string(proof), want) {
			t.Errorf("the registry proof no longer holds %s", want)
		}
	}
	script, err := os.ReadFile("../../../scripts/dockerproofs.mjs")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"BAORI_TEST_IMAGE_REGISTRY: '127.0.0.1:5055'", "'image-registry'"} {
		if !strings.Contains(string(script), want) {
			t.Errorf("npm run test:dockerproofs no longer gives the registry proof %s", want)
		}
	}
}
