package drivertest_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// fixtures is where imagesig keeps a payload cosign signed through baori's own signing path.
const fixtures = "../../imagesig/testdata"

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(fixtures, name)) //nolint:gosec // a fixed test path
	if err != nil {
		t.Fatal(err)
	}
	return bytes.TrimSpace(data)
}

// @obligation AC-19
// TestSignerEmitsTheProductionFormat holds drivertest's signer to the one cosign simple-signing format baori build and
// baori ship sign: its payload is byte for byte the document the production path made for the same repository and
// digest, and imagesig.CheckImage accepts what it signs while refusing another digest or another key.
func TestSignerEmitsTheProductionFormat(t *testing.T) {
	digest := string(fixture(t, "digest"))
	const repository = "registry.example.test/acme/agent"
	if got, want := drivertest.Payload(repository, digest), fixture(t, "payload.json"); !bytes.Equal(got, want) {
		t.Fatalf("the signer's payload is\n%s\nnot the production payload\n%s", got, want)
	}
	signer := drivertest.NewSigner(t)
	signed := signer.Image(t, repository, digest)
	key, err := imagesig.ParseKey(signer.PublicPEM(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := imagesig.CheckImage(key, signed.Repository, signed.Digest, signed.Payload, signed.Signature); err != nil {
		t.Fatalf("imagesig refuses the signer's image: %v", err)
	}
	other := drivertest.Digest(2)
	if err := imagesig.CheckImage(key, repository, other, signed.Payload, signed.Signature); !errors.Is(err,
		imagesig.ErrDigestMismatch) {
		t.Fatalf("another digest gave %v", err)
	}
	stranger := drivertest.NewSigner(t)
	if err := imagesig.CheckImage(stranger.Public(), repository, digest, signed.Payload, signed.Signature); !errors.Is(
		err, imagesig.ErrWrongKey) {
		t.Fatalf("another key gave %v", err)
	}
	if !strings.HasPrefix(drivertest.Digest(1), "sha256:") {
		t.Fatalf("a release digest is %q", drivertest.Digest(1))
	}
}
