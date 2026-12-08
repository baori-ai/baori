package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/deploy/agentimage"
	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// embeddedPin is the runtime pin this build of deploy installs. Baori's release pipeline writes it.
//
//go:embed runtime-pin.json
var embeddedPin []byte

// PinFileKey names a local pin file read instead of the embedded one. It is for the compose tests only.
const PinFileKey = "BAORI_DEPLOY_PIN_FILE"

// StepPin is the step that reads and checks the runtime pin.
const StepPin = "check the runtime pin"

// Pin is the runtime and connector images this build installs, each by digest with its cosign simple-signing payload,
// its cosign signature and Baori's two release locks over that payload.
type Pin struct {
	Runtime   PinnedImage `json:"runtime"`
	Connector PinnedImage `json:"connector"`
}

// PinnedImage is one pinned image: repository@sha256:<64 hex>, its payload and cosign signature as base64, and the
// release root's two locks (C3, FR-15): one DSSE signature {keyid, sig} per suite signing.longLived algorithm over the
// PAE of imagesig.LockPayloadType and the payload, each by a key of the release key generation.
type PinnedImage struct {
	Image     string                  `json:"image"`
	Payload   []byte                  `json:"payload"`
	Signature []byte                  `json:"signature"`
	Locks     []twolock.WireSignature `json:"locks,omitempty"`
}

const updateBaori = "Update Baori, then run baori deploy again."

func pinRefusal(err error) *refusal {
	return refuse(StepPin, chain.CodeDeployPinMismatch, updateBaori, err)
}

// readPin reads the embedded pin, or the local pin file the test-only setting names.
func readPin(env func(string) string) (Pin, error) {
	data := embeddedPin
	if path := overrideOf(env, PinFileKey); path != "" {
		read, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			return Pin{}, pinRefusal(errors.New("the local runtime pin file could not be read"))
		}
		data = read
	}
	var pin Pin
	if err := json.Unmarshal(data, &pin); err != nil {
		return Pin{}, pinRefusal(errors.New("the runtime pin is not readable"))
	}
	return pin, nil
}

// check gives the pinned image once its digest form, its signature and both its release locks pass. Any digest other
// than the one the signed payload names, any payload whose signature does not verify with the release key, and any
// payload without both locks of the release key generation (a cosign- or Sigstore-only release, or one lock) is a pin
// mismatch; an image named by tag is never fetched.
func (p PinnedImage) check(key cryptojob.PublicKey) (drivers.ImageRef, error) {
	if p.Image == "" {
		return drivers.ImageRef{}, pinRefusal(errors.New("this build of deploy pins no runtime image"))
	}
	repository, digest, err := imagesig.ParseRef(p.Image)
	if err != nil {
		return drivers.ImageRef{}, pinRefusal(errors.New("the pinned image is not named by digest"))
	}
	err = imagesig.CheckImage(key, repository, digest, p.Payload, p.Signature)
	if errors.Is(err, imagesig.ErrDigestMismatch) || errors.Is(err, imagesig.ErrRepositoryMismatch) {
		return drivers.ImageRef{}, pinRefusal(errors.New("the runtime image's digest differs from the pin"))
	}
	if err != nil {
		return drivers.ImageRef{}, pinRefusal(fmt.Errorf("the pinned image's signature does not verify with "+
			"Baori's release key: %w", err))
	}
	locks, ok := releaseLocks(key.ID)
	if !ok {
		return drivers.ImageRef{}, pinRefusal(errors.New("the release key is not a whole generation of Baori's " +
			"release locks"))
	}
	if _, err := imagesig.CheckLocks(locks, repository, digest, p.Payload, p.Locks, time.Now()); err != nil {
		return drivers.ImageRef{}, pinRefusal(fmt.Errorf("the pinned image does not carry both of Baori's release "+
			"locks: %w", err))
	}
	return drivers.ImageRef{Repository: repository, Digest: digest, Payload: p.Payload, Signature: p.Signature}, nil
}

// matches refuses a runtime named elsewhere that is not the pinned one. The AWS base image setting names the
// customer's repository, where the agent image lives, so only a digest it names is held to the pin; a name that is not
// a repository, with or without a digest, is refused.
func (p PinnedImage) matches(named string) error {
	if named == "" {
		return nil
	}
	_, digest, err := agentimage.Repository(named)
	if err != nil {
		return pinRefusal(errors.New("the base image setting is not a repository name, with or without a digest"))
	}
	if _, pinned, _ := strings.Cut(p.Image, "@"); digest != "" && digest != pinned {
		return pinRefusal(errors.New("the runtime image named for this target differs from the pin"))
	}
	return nil
}

// overridesAllowed says whether this build reads the test-only pin and key files: a go test binary, or a binary built
// with the deploytest tag. A shipped build is neither, so it reads only the embedded pin and release key.
//
//nolint:gochecknoglobals // a test swaps it to act as a shipped build
var overridesAllowed = func() bool { return deployTestTag || testing.Testing() }

// overrideOf reads one test-only setting, or nothing in a shipped build.
func overrideOf(env func(string) string, key string) string {
	if !overridesAllowed() {
		return ""
	}
	return env(key)
}

// embeddedReleaseKey is Baori's release key generation, the one the runtime pin is signed with: a JSON list of the
// key records (FR-48) of one generation, one key per suite signing.longLived algorithm. Baori's release pipeline
// writes it beside runtime-pin.json; the customer gives no key.
//
//go:embed release-key.pub
var embeddedReleaseKey []byte

// PinKeyFileKey names a local release key file read instead of the embedded one, beside PinFileKey. It is for the
// tests only.
const PinKeyFileKey = "BAORI_DEPLOY_PIN_KEY_FILE"

const noReleaseKey = "Update Baori to a version that carries its release key, then run baori deploy again."

// generations holds each release key generation releaseKey read, by the id of its ECDSA P-256 key, so the pin check
// finds the locks of the key it was given.
var generations sync.Map //nolint:gochecknoglobals // filled only by releaseKey from the embedded or test key file

// releaseLocks is the release key generation releaseKey read for the key id.
func releaseLocks(id cryptojob.KeyID) (twolock.Keys, bool) {
	keys, ok := generations.Load(id)
	if !ok {
		return nil, false
	}
	locks, ok := keys.(twolock.Keys)
	return locks, ok
}

// releaseKey reads Baori's release key generation, the embedded one or the local file the test-only setting names,
// and gives its ECDSA P-256 key: the key the cosign signature beside each pinned image verifies with. The generation
// must hold exactly one key of each suite signing.longLived algorithm, all of one generation.
func releaseKey(env func(string) string) (cryptojob.PublicKey, error) {
	data := embeddedReleaseKey
	if path := overrideOf(env, PinKeyFileKey); path != "" {
		read, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			return cryptojob.PublicKey{}, refuse(StepKey, CodeKeyUnreadable, noReleaseKey,
				errors.New("the local release key file could not be read"))
		}
		data = read
	}
	if strings.TrimSpace(string(data)) == "" {
		return cryptojob.PublicKey{}, refuse(StepKey, CodeKeyUnset, noReleaseKey,
			errors.New("this build of deploy carries no release key"))
	}
	keys, err := twolock.ParseRecords(data)
	if err != nil {
		return cryptojob.PublicKey{}, refuse(StepKey, CodeKeyUnreadable, noReleaseKey,
			errors.New("the release key is not a list of key records"))
	}
	key, err := wholeGeneration(keys)
	if err != nil {
		return cryptojob.PublicKey{}, refuse(StepKey, CodeKeyUnreadable, noReleaseKey, err)
	}
	generations.Store(key.ID, keys)
	return key, nil
}

// wholeGeneration gives the ECDSA P-256 key of a release key generation holding exactly one key of each required
// lock, all of one generation.
func wholeGeneration(keys twolock.Keys) (cryptojob.PublicKey, error) {
	byAlg := map[string]cryptojob.PublicKey{}
	generation := ""
	for _, k := range keys {
		if _, twice := byAlg[k.Algorithm]; twice || (generation != "" && k.Generation != generation) {
			return cryptojob.PublicKey{}, errors.New("the release key holds more than one generation")
		}
		generation, byAlg[k.Algorithm] = k.Generation, k
	}
	for _, alg := range twolock.Required() {
		if _, ok := byAlg[alg]; !ok {
			return cryptojob.PublicKey{}, errors.New("the release key has no " + alg + " key")
		}
	}
	if len(byAlg) != len(twolock.Required()) {
		return cryptojob.PublicKey{}, errors.New("the release key holds a key of an algorithm the suite does not sign with")
	}
	return byAlg[cryptojob.AlgECDSAP256], nil
}
