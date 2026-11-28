package main

import (
	"crypto/ecdsa"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/baori-ai/baori/runtime/cmd/deploy/agentimage"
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

// Pin is the runtime and connector images this build installs, each by digest with its cosign simple-signing payload
// and signature.
type Pin struct {
	Runtime   PinnedImage `json:"runtime"`
	Connector PinnedImage `json:"connector"`
}

// PinnedImage is one pinned image: repository@sha256:<64 hex>, and its payload and signature as base64.
type PinnedImage struct {
	Image     string `json:"image"`
	Payload   []byte `json:"payload"`
	Signature []byte `json:"signature"`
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

// check gives the pinned image once its digest form and signature pass. Any digest other than the one the signed
// payload names, and any payload whose signature does not verify with the release key, is a pin mismatch; an image
// named by tag is never fetched.
func (p PinnedImage) check(key *ecdsa.PublicKey) (drivers.ImageRef, error) {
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
