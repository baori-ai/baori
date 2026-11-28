// Package agentimage is the agent image half of deploy --target aws. A project's agent image is built FROM the pinned
// runtime, so it holds the project's files from the function's first start. Before a push, ProveFrom reads both
// images from the local Docker Engine and proves the agent image is built FROM the pinned runtime: its RootFS layers
// start with the runtime's layers. A label is never proof. Push then names the image in the customer's repository and
// pushes it with a registry login held in memory only, giving repository@sha256 of the manifest the registry stored.
// At deploy, Check reads the customer-signed payload: the signature must verify under the customer's key and the
// runtime digest the payload binds must equal the pin Baori's release key checked. Deploy reads no local engine, so it
// runs from any machine that has the signed payload.
package agentimage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	dockerengine "github.com/baori-ai/baori/runtime/internal/egret/engine"
)

// RuntimeDigestKey is the key of the signed payload's optional map that holds the pinned runtime digest.
const RuntimeDigestKey = "baori.runtime-digest"

// The sentences an agent image step is refused with.
var (
	// ErrNotFrom refuses an agent image whose layers do not start with the pinned runtime's layers.
	ErrNotFrom = errors.New("the agent image is not built FROM the pinned runtime, because its layers do not start " +
		"with the runtime's layers")
	// ErrNoRuntimeLayers refuses a pinned runtime the local engine gives no layers for.
	ErrNoRuntimeLayers = errors.New("the local engine gives no layers for the pinned runtime image")
	// ErrNoRepository refuses a push when no customer repository is named.
	ErrNoRepository = errors.New("no customer repository is named to push the agent image to")
	// ErrBadRepository refuses a customer repository named by tag or by a malformed digest.
	ErrBadRepository = errors.New("the customer repository is not a repository name, with or without @sha256:<64 hex>")
)

// Engine is the part of the Docker Engine API the push reads and writes; the engine package's Client is one.
type Engine interface {
	Layers(ctx context.Context, image string) ([]string, error)
	TagImage(ctx context.Context, image, repository, tag string) error
	PushImage(ctx context.Context, ref string, auth dockerengine.RegistryAuth) (string, error)
}

// Login gives the registry login a push sends. It is fetched only after the FROM proof passes.
type Login func(ctx context.Context) (dockerengine.RegistryAuth, error)

// ProveFrom reads the layers of runtime, repository@sha256 of the pinned runtime, and of agent, the local agent image,
// and refuses unless the agent's layers start with every one of the runtime's. It gives the agent's layers.
func ProveFrom(ctx context.Context, engine Engine, runtime, agent string) ([]string, error) {
	base, err := engine.Layers(ctx, runtime)
	if err != nil {
		return nil, fmt.Errorf("the local engine could not read the pinned runtime image %s: %w", runtime, err)
	}
	if len(base) == 0 {
		return nil, ErrNoRuntimeLayers
	}
	layers, err := engine.Layers(ctx, agent)
	if err != nil {
		return nil, fmt.Errorf("the local engine could not read the agent image %s: %w", agent, err)
	}
	if len(layers) < len(base) {
		return nil, ErrNotFrom
	}
	for i, layer := range base {
		if layers[i] != layer {
			return nil, ErrNotFrom
		}
	}
	return layers, nil
}

// Push proves agent is built FROM runtime, then names it in repository with a tag drawn from its layers and pushes it
// with the login. It gives repository@<manifest digest>. Nothing is tagged, logged in or pushed when the proof fails.
func Push(ctx context.Context, engine Engine, runtime, agent, repository string, login Login) (string, error) {
	if repository == "" {
		return "", ErrNoRepository
	}
	layers, err := ProveFrom(ctx, engine, runtime, agent)
	if err != nil {
		return "", err
	}
	tag := TagOf(layers)
	if err := engine.TagImage(ctx, agent, repository, tag); err != nil {
		return "", fmt.Errorf("the local engine could not name the agent image in %s: %w", repository, err)
	}
	auth, err := login(ctx)
	if err != nil {
		return "", fmt.Errorf("the registry login could not be fetched: %w", err)
	}
	digest, err := engine.PushImage(ctx, repository+":"+tag, auth)
	if err != nil {
		return "", fmt.Errorf("the agent image push to %s failed: %w", repository, err)
	}
	return repository + "@" + digest, nil
}

// TagOf is the tag a push names the agent image with: agent- and twelve hex of the hash of its layers, so the same
// image gets the same tag and a repository with immutable tags takes each image once.
func TagOf(layers []string) string {
	sum := sha256.Sum256([]byte(strings.Join(layers, "\n")))
	return "agent-" + hex.EncodeToString(sum[:])[:12]
}

// Repository reads the customer repository setting: a repository name alone, or repository@sha256:<64 hex>. It gives
// the repository and the digest, empty when none is named.
func Repository(named string) (repository, digest string, err error) {
	repository, digest, _ = strings.Cut(named, "@")
	slash := strings.LastIndex(repository, "/")
	if repository == "" || strings.LastIndex(repository, ":") > slash || strings.ContainsAny(repository, " \t") {
		return "", "", ErrBadRepository
	}
	if digest != "" && !validDigest(digest) {
		return "", "", ErrBadRepository
	}
	return repository, digest, nil
}

func validDigest(digest string) bool {
	hexPart, ok := strings.CutPrefix(digest, "sha256:")
	if !ok || len(hexPart) != sha256.Size*2 {
		return false
	}
	_, err := hex.DecodeString(hexPart)
	return err == nil && strings.ToLower(hexPart) == hexPart
}
