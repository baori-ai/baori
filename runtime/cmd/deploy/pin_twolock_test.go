package main

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// releaseFile writes key records as the test-only release key file.
func releaseFile(t *testing.T, records []twolock.KeyRecord) func(string) string {
	t.Helper()
	data, err := json.Marshal(records)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "release-key.pub")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return func(key string) string { return map[string]string{PinKeyFileKey: path}[key] }
}

// releasePinned is a runtime image signed by the release generation: its cosign signature by the ECDSA key and both
// release locks.
func releasePinned(t *testing.T, g twolock.Generation) PinnedImage {
	t.Helper()
	image := drivertest.NewSigner(t).Image(t, "registry.example/baori/runtime", drivertest.Digest(1))
	cosign, err := cryptojob.Sign(suite.JobSignLongLived, g.Keys[0], image.Payload)
	if err != nil {
		t.Fatal(err)
	}
	locks, err := imagesig.SignLocks(g, image.Payload)
	if err != nil {
		t.Fatal(err)
	}
	return PinnedImage{
		Image: image.Repository + "@" + image.Digest, Payload: image.Payload,
		Signature: []byte(base64.StdEncoding.EncodeToString(cosign.Value)), Locks: locks,
	}
}

// @obligation AC-20 AC-21 AC-22 AC-23
// TestAC20AC21AC22AC23TheReleaseRootNeedsBothLocksOfTheReleaseGeneration passes a pin carrying both release locks
// and refuses one carrying the cosign signature alone, one lock, or one lock of each of two generations.
func TestAC20AC21AC22AC23TheReleaseRootNeedsBothLocksOfTheReleaseGeneration(t *testing.T) {
	g, err := twolock.NewGeneration("release-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	key, err := releaseKey(releaseFile(t, g.Records(time.Now().Add(-time.Hour))))
	if err != nil {
		t.Fatal(err)
	}
	pinned := releasePinned(t, g)
	if _, err := pinned.check(key); err != nil {
		t.Fatalf("both release locks gave %v", err)
	}
	other, _ := twolock.NewGeneration("release-0", nil)
	otherLocks, _ := imagesig.SignLocks(other, pinned.Payload)
	for name, locks := range map[string][]twolock.WireSignature{
		"cosign only":          nil,
		"one lock":             pinned.Locks[:1],
		"one of each of two":   {pinned.Locks[0], otherLocks[1]},
		"another generation's": otherLocks,
	} {
		cut := pinned
		cut.Locks = locks
		if _, err := cut.check(key); err == nil {
			t.Errorf("%s passed", name)
		}
	}
}

// TestTheReleaseKeyMustBeOneWholeGeneration refuses an empty, unreadable or partial release key generation.
func TestTheReleaseKeyMustBeOneWholeGeneration(t *testing.T) {
	g, _ := twolock.NewGeneration("release-1", nil)
	h, _ := twolock.NewGeneration("release-2", nil)
	from := time.Now().Add(-time.Hour)
	for name, records := range map[string][]twolock.KeyRecord{
		"ecdsa only":      g.Records(from)[:1],
		"two generations": {g.Records(from)[0], h.Records(from)[1]},
		"two ecdsa":       append(g.Records(from), h.Records(from)[0]),
	} {
		if _, err := releaseKey(releaseFile(t, records)); err == nil {
			t.Errorf("%s was read", name)
		}
	}
	if _, err := releaseKey(func(string) string { return "/nowhere/key" }); err == nil {
		t.Error("a missing key file was read")
	}
	path := filepath.Join(t.TempDir(), "k")
	_ = os.WriteFile(path, []byte("not json"), 0o600)
	if _, err := releaseKey(func(string) string { return path }); err == nil {
		t.Error("a PEM or junk key file was read")
	}
	if _, ok := releaseLocks("k1:unknown"); ok {
		t.Error("an unknown key had locks")
	}
}
