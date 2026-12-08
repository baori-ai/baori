package imagesig_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

const (
	lockRepo   = "registry.example/baori/runtime"
	lockDigest = "sha256:" + "ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12"
)

func lockNow() time.Time { return time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC) }

func lockPayload(t *testing.T, digest, reference string) []byte {
	t.Helper()
	var doc struct {
		Critical struct {
			Identity struct {
				Reference string `json:"docker-reference"`
			} `json:"identity"`
			Image struct {
				Digest string `json:"docker-manifest-digest"`
			} `json:"image"`
			Type string `json:"type"`
		} `json:"critical"`
	}
	doc.Critical.Type = imagesig.SimpleSigningType
	doc.Critical.Image.Digest = digest
	doc.Critical.Identity.Reference = reference
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func releaseGeneration(t *testing.T, id string) twolock.Generation {
	t.Helper()
	g, err := twolock.NewGeneration(id, nil)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// TestCheckLocksHoldsTheImageToItsPayload refuses no keys, a tag-only image, another digest and another repository.
func TestCheckLocksHoldsTheImageToItsPayload(t *testing.T) {
	g := releaseGeneration(t, "release-1")
	keys := g.Public(lockNow().Add(-time.Hour))
	payload := lockPayload(t, lockDigest, "registry.example/other:v1")
	locks, _ := imagesig.SignLocks(g, payload)
	other := "sha256:" + strings.Repeat("cd", 32)
	cases := map[string]struct {
		keys    twolock.KeySet
		digest  string
		payload []byte
		want    error
	}{
		"no keys":          {nil, lockDigest, payload, imagesig.ErrNoKey},
		"a tag only":       {keys, "latest", payload, imagesig.ErrTagOnly},
		"another digest":   {keys, other, payload, imagesig.ErrDigestMismatch},
		"no payload":       {keys, lockDigest, nil, imagesig.ErrUnsigned},
		"another repo":     {keys, lockDigest, payload, imagesig.ErrRepositoryMismatch},
		"not a simple doc": {keys, lockDigest, []byte(`{}`), imagesig.ErrTampered},
		"not json":         {keys, lockDigest, []byte(`{`), imagesig.ErrTampered},
	}
	for name, c := range cases {
		if _, err := imagesig.CheckLocks(c.keys, lockRepo, c.digest, c.payload, locks, lockNow()); !errors.Is(err,
			c.want) {
			t.Errorf("%s: gave %v, want %v", name, err, c.want)
		}
	}
}
