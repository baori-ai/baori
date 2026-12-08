package agentimage

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	dockerengine "github.com/baori-ai/baori/runtime/internal/egret/engine"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// The sentences a deploy of an agent image is refused with.
var (
	// ErrRuntimeMismatch refuses a signed payload that binds a runtime other than the pinned one, or none.
	ErrRuntimeMismatch = errors.New("the signed payload binds a runtime digest other than the pinned runtime")
	// ErrOtherRepository refuses an agent image outside the customer repository the setting names.
	ErrOtherRepository = errors.New("the agent image is not in the customer repository the target's base image " +
		"setting names")
	// ErrUnreadableFile refuses a payload, signature or key file that cannot be read.
	ErrUnreadableFile = errors.New("a file given to --image-payload, --image-signature or --image-key cannot be read")
	// ErrBadLogin refuses a registry login that is not base64 JSON of a user name, password and registry address.
	ErrBadLogin = errors.New("the registry login is not a user name, password and registry address")
)

// Files are the paths deploy --image reads: the signed payload, its signature and the customer's PEM public key.
type Files struct {
	Payload, Signature, Key string
}

// Signed is a read agent image: the image to deploy, with its payload and signature, and the customer's key.
type Signed struct {
	Image drivers.ImageRef
	Key   cryptojob.PublicKey
}

// Read reads the payload, signature and key files of image, repository@sha256:<64 hex>.
func Read(image string, files Files) (Signed, error) {
	repository, digest, err := imagesig.ParseRef(image)
	if err != nil {
		return Signed{}, fmt.Errorf("the agent image is not named repository@sha256:<64 hex>: %w", err)
	}
	payload, err := os.ReadFile(filepath.Clean(files.Payload))
	if err != nil {
		return Signed{}, ErrUnreadableFile
	}
	signature, err := os.ReadFile(filepath.Clean(files.Signature))
	if err != nil {
		return Signed{}, ErrUnreadableFile
	}
	pem, err := os.ReadFile(filepath.Clean(files.Key))
	if err != nil {
		return Signed{}, ErrUnreadableFile
	}
	key, err := imagesig.ParseKey(pem)
	if err != nil {
		return Signed{}, fmt.Errorf("the --image-key file is not a PEM P-256 public key: %w", err)
	}
	return Signed{
		Image: drivers.ImageRef{Repository: repository, Digest: digest, Payload: payload, Signature: signature},
		Key:   key,
	}, nil
}

// boundRuntime is the part of the signed payload that binds the FROM proof.
type boundRuntime struct {
	Optional map[string]string `json:"optional"`
}

// Check refuses a signed agent image unless its signature verifies under the customer's key for its repository and
// digest, the runtime digest its payload binds equals pinned, the digest Baori's release key checked, and, when the
// customer repository is named, the image is in it.
func Check(s Signed, pinned, customerRepository string) error {
	image := s.Image
	if customerRepository != "" && image.Repository != customerRepository {
		return ErrOtherRepository
	}
	err := imagesig.CheckImage(s.Key, image.Repository, image.Digest, image.Payload, image.Signature)
	if err != nil {
		return fmt.Errorf("the agent image's signature does not verify with the --image-key: %w", err)
	}
	var bound boundRuntime
	if err := json.Unmarshal(image.Payload, &bound); err != nil || bound.Optional[RuntimeDigestKey] != pinned {
		return ErrRuntimeMismatch
	}
	return nil
}

// LoginOf reads a registry login from the X-Registry-Auth form, base64 URL encoding of its JSON, the form the ECR
// token gives it in. The login stays in memory; an error never quotes it.
func LoginOf(header string) (dockerengine.RegistryAuth, error) {
	raw, err := base64.URLEncoding.DecodeString(header)
	if err != nil {
		return dockerengine.RegistryAuth{}, ErrBadLogin
	}
	var auth dockerengine.RegistryAuth
	if json.Unmarshal(raw, &auth) != nil || auth.Username == "" || auth.Password == "" || auth.ServerAddress == "" {
		return dockerengine.RegistryAuth{}, ErrBadLogin
	}
	return auth, nil
}
