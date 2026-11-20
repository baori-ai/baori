//go:build dockerproofs

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Proves AC-E2c.
// TestAnImageIsSignedWithTheCustomersKeyAndVerified proves E2 locally: a test key signs an image
// digest, verification passes, and a wrong key or a tampered image is refused. It exercises the same
// cosign sign-blob / verify-blob mechanism baori build signs and verifies through, over a real built
// image's digest. These are LOCAL figures under Docker and cosign, not AWS.
func TestAnImageIsSignedWithTheCustomersKeyAndVerified(t *testing.T) {
	if _, err := exec.LookPath("cosign"); err != nil {
		t.Fatalf("the dockerproofs signing build needs cosign on the PATH: %v", err)
	}
	image := os.Getenv(runtimeImageEnv)
	if image == "" {
		t.Fatalf("the dockerproofs signing build needs %s set to a built image", runtimeImageEnv)
	}
	dir := t.TempDir()
	customer := generateKey(t, dir, "customer")
	attacker := generateKey(t, dir, "attacker")
	digest := imageDigest(t, image)
	blob := writeBlob(t, dir, "digest", digest)

	signature := signBlob(t, dir, customer+".key", blob)
	if !verifyBlob(t, customer+".pub", signature, blob) {
		t.Fatalf("the image signed with the customer key did not verify")
	}
	if verifyBlob(t, attacker+".pub", signature, blob) {
		t.Fatalf("a signature checked against the wrong key was accepted")
	}
	tampered := writeBlob(t, dir, "tampered", digest+"00")
	if verifyBlob(t, customer+".pub", signature, tampered) {
		t.Fatalf("a tampered image was accepted")
	}
	t.Logf("LOCAL signing proof (local cosign): signed %s, verified, wrong key and tamper refused", digest)
}

func generateKey(t *testing.T, dir, name string) string {
	t.Helper()
	base := filepath.Join(dir, name)
	cmd := exec.Command("cosign", "generate-key-pair", "--output-key-prefix", base) //nolint:gosec // fixed args
	cmd.Env = append(os.Environ(), "COSIGN_PASSWORD=")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generating the %s key: %v\n%s", name, err, out)
	}
	return base
}

func imageDigest(t *testing.T, image string) string {
	t.Helper()
	out, err := exec.Command("docker", "image", "inspect", image, "--format", "{{.Id}}").Output() //nolint:gosec // the built image
	if err != nil {
		t.Fatalf("reading the image digest: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func writeBlob(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("writing the blob: %v", err)
	}
	return path
}

func signBlob(t *testing.T, dir, key, blob string) string {
	t.Helper()
	cmd := exec.Command("cosign", "sign-blob", "--yes", "--key", key, blob) //nolint:gosec // fixed args
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "COSIGN_PASSWORD=")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("signing the blob: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func verifyBlob(t *testing.T, key, signature, blob string) bool {
	t.Helper()
	sig := writeBlob(t, t.TempDir(), "signature", signature)
	cmd := exec.Command("cosign", "verify-blob", "--key", key, "--signature", sig, blob) //nolint:gosec // fixed args
	return cmd.Run() == nil
}
