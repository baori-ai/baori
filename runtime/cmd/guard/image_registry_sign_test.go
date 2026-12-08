//go:build dockerproofs

package main

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// registryEnv names the local registry:2 of npm run test:dockerproofs, 127.0.0.1:5055.
const registryEnv = "BAORI_TEST_IMAGE_REGISTRY"

// offlineSign keeps cosign off the network: no transparency log and no signing config fetched, the old signature
// layout a plain registry:2 serves, over plain HTTP on the loopback registry.
func offlineSign() []string {
	return []string{
		"--use-signing-config=false", "--tlog-upload=false", "--new-bundle-format=false", "--allow-http-registry",
	}
}

// regImage is one image pushed to the local registry, named by its repository and digest.
type regImage struct {
	repository, digest string
}

func (p regImage) ref() string { return p.repository + "@" + p.digest }

// regKeys is a cosign key pair made inside the test; its paths are never logged.
type regKeys struct {
	private, public string
}

// registrySigning is what each registry proof starts from: a folder of its own, the customer's key, an image pushed
// and signed by digest, and the payload and signature cosign stored beside it in the registry.
type registrySigning struct {
	dir                string
	customer           regKeys
	image              regImage
	payload, signature []byte
}

func registryOf(t *testing.T) string {
	t.Helper()
	for _, tool := range []string{"cosign", "docker"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Fatalf("the registry signing proof needs %s on the PATH: %v", tool, err)
		}
	}
	registry := os.Getenv(registryEnv)
	if registry == "" {
		t.Fatal(registryEnv + " is not set; run npm run test:dockerproofs, which brings up the image-registry service")
	}
	return registry
}

// regQuiet takes the test's own folder out of tool output, so no key path is logged.
func regQuiet(out []byte, dir string) string {
	return strings.ReplaceAll(string(out), dir, "<keys>")
}

func regRun(t *testing.T, dir, name string, args ...string) ([]byte, error) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), name, args...) //nolint:gosec // fixed tools, arguments made by the test
	cmd.Env = append(os.Environ(), "COSIGN_PASSWORD=")
	out, err := cmd.CombinedOutput()
	return []byte(regQuiet(out, dir)), err
}

func regMust(t *testing.T, dir, name string, args ...string) []byte {
	t.Helper()
	out, err := regRun(t, dir, name, args...)
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", name, args[0], err, out)
	}
	return out
}

func regMakeKeys(t *testing.T, dir, name string) regKeys {
	t.Helper()
	base := filepath.Join(dir, name)
	regMust(t, dir, "cosign", "generate-key-pair", "--output-key-prefix", base)
	return regKeys{private: base + ".key", public: base + ".pub"}
}

// regPush builds a one-file image from scratch, so no base image is pulled, pushes it to the registry by tag and
// gives it by digest.
func regPush(t *testing.T, registry, dir, name string) regImage {
	t.Helper()
	context := filepath.Join(dir, name)
	random := make([]byte, 8)
	_, _ = rand.Read(random)
	if err := os.MkdirAll(context, 0o700); err != nil {
		t.Fatal(err)
	}
	for file, body := range map[string]string{"Dockerfile": "FROM scratch\nCOPY f /f\n", "f": hex.EncodeToString(random)} {
		if err := os.WriteFile(filepath.Join(context, file), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	tag := registry + "/baori-sign-" + hex.EncodeToString(random[:4]) + ":" + name
	regMust(t, dir, "docker", "build", "-q", "-t", tag, context)
	t.Cleanup(func() { _, _ = regRun(t, dir, "docker", "image", "rm", "-f", tag) })
	regMust(t, dir, "docker", "push", "-q", tag)
	named := strings.TrimSpace(string(regMust(t, dir, "docker", "image", "inspect", tag, "--format",
		"{{index .RepoDigests 0}}")))
	repository, digest, err := imagesig.ParseRef(named)
	if err != nil {
		t.Fatalf("the pushed image is named %q: %v", named, err)
	}
	return regImage{repository: repository, digest: digest}
}

func signInRegistry(t *testing.T, dir string, key regKeys, image regImage) {
	t.Helper()
	regMust(t, dir, "cosign", append(append([]string{"sign", "--yes", "--key", key.private}, offlineSign()...),
		image.ref())...)
}

func verifiesInRegistry(t *testing.T, dir string, key regKeys, image regImage) bool {
	t.Helper()
	_, err := regRun(t, dir, "cosign", "verify", "--key", key.public, "--insecure-ignore-tlog=true",
		"--allow-http-registry", image.ref())
	return err == nil
}

// regDownloaded reads the simple-signing payload and base64 signature cosign stored for the image, or nothing.
func regDownloaded(t *testing.T, dir string, image regImage) (payload, signature []byte) {
	t.Helper()
	out, err := regRun(t, dir, "cosign", "download", "signature", "--allow-http-registry", image.ref())
	if err != nil {
		return nil, nil
	}
	for line := range bytes.SplitSeq(out, []byte("\n")) {
		var stored struct {
			Payload         string `json:"Payload"`
			Base64Signature string `json:"Base64Signature"`
		}
		if json.Unmarshal(line, &stored) != nil || stored.Payload == "" {
			continue
		}
		body, err := base64.StdEncoding.DecodeString(stored.Payload)
		if err != nil {
			t.Fatalf("the stored payload is not base64: %v", err)
		}
		return body, []byte(stored.Base64Signature)
	}
	return nil, nil
}

func regKeyOf(t *testing.T, key regKeys) cryptojob.PublicKey {
	t.Helper()
	data, err := os.ReadFile(key.public)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := imagesig.ParseKey(data)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func signedInRegistry(t *testing.T) registrySigning {
	t.Helper()
	registry, dir := registryOf(t), t.TempDir()
	s := registrySigning{dir: dir, customer: regMakeKeys(t, dir, "customer")}
	s.image = regPush(t, registry, dir, "signed")
	signInRegistry(t, dir, s.customer, s.image)
	s.payload, s.signature = regDownloaded(t, dir, s.image)
	return s
}

// @obligation AC-16
// @obligation AC-21
// TestAPushedImageIsSignedAndVerifiedInTheRegistry pushes an image to the local registry:2, signs it by digest with a
// key made in the test and verifies it by digest with stock cosign; the payload cosign stored is byte for byte the
// simple-signing document baori build, baori ship and drivertest make, and imagesig.CheckImage accepts it.
func TestAPushedImageIsSignedAndVerifiedInTheRegistry(t *testing.T) {
	s := signedInRegistry(t)
	if !strings.HasPrefix(s.image.repository, os.Getenv(registryEnv)+"/") {
		t.Fatalf("the image went to %s, not the local registry", s.image.repository)
	}
	if !verifiesInRegistry(t, s.dir, s.customer, s.image) {
		t.Fatal("cosign verify by digest refused the image signed with the customer's key")
	}
	if want := drivertest.Payload(s.image.repository, s.image.digest); !bytes.Equal(s.payload, want) {
		t.Fatalf("the registry holds the payload\n%s\nnot the one format\n%s", s.payload, want)
	}
	err := imagesig.CheckImage(regKeyOf(t, s.customer), s.image.repository, s.image.digest, s.payload, s.signature)
	if err != nil {
		t.Fatalf("imagesig refused the registry signature: %v", err)
	}
	t.Logf("registry proof: %s signed and verified by digest in the local registry", s.image.digest)
}

// @obligation AC-17
// TestRegistryRefusesUnsignedTamperedTagOnlyAndWrongKey checks, against the same registry, an image never signed, a
// signature moved to another digest, a reference by tag only and a key the customer never signed with: cosign verify
// refuses each it can see, and imagesig refuses each with its own error.
func TestRegistryRefusesUnsignedTamperedTagOnlyAndWrongKey(t *testing.T) {
	s := signedInRegistry(t)
	key := regKeyOf(t, s.customer)
	unsigned := regPush(t, os.Getenv(registryEnv), s.dir, "unsigned")
	if verifiesInRegistry(t, s.dir, s.customer, unsigned) {
		t.Fatal("cosign verify accepted an image nobody signed")
	}
	payload, signature := regDownloaded(t, s.dir, unsigned)
	stranger := regMakeKeys(t, s.dir, "stranger")
	if verifiesInRegistry(t, s.dir, stranger, s.image) {
		t.Fatal("cosign verify accepted the image with a key that never signed it")
	}
	refusals := map[string]struct {
		got  error
		want error
	}{
		"unsigned": {
			imagesig.CheckImage(key, unsigned.repository, unsigned.digest, payload, signature),
			imagesig.ErrUnsigned,
		},
		"tampered digest": {
			imagesig.CheckImage(key, s.image.repository, unsigned.digest, s.payload, s.signature),
			imagesig.ErrDigestMismatch,
		},
		"tag only": {
			imagesig.CheckImage(key, s.image.repository+":signed", "", s.payload, s.signature),
			imagesig.ErrTagOnly,
		},
		"wrong key": {imagesig.CheckImage(regKeyOf(t, stranger), s.image.repository, s.image.digest, s.payload,
			s.signature), imagesig.ErrWrongKey},
	}
	for name, refusal := range refusals {
		if !errors.Is(refusal.got, refusal.want) {
			t.Errorf("the %s image gave %v, want %v", name, refusal.got, refusal.want)
		}
	}
}
