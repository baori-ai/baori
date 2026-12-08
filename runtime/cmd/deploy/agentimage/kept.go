package agentimage

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// ReleasesDir is the folder under the project that holds one release record per target and environment.
const ReleasesDir = ".baori/releases"

// maxRecordBytes caps a release record read, so a planted file cannot fill memory.
const maxRecordBytes = 4 << 20

// Recovery is the sentence a refused rollback ends with when no kept release can be used.
const Recovery = "redeploy the earlier commit with baori deploy, which builds, pushes and signs the image again"

// The sentences a rollback to a kept image is refused with.
var (
	// ErrNothingKept refuses a rollback when no release record, or no earlier release in it, is kept.
	ErrNothingKept = errors.New("no earlier release is kept to roll back to, so " + Recovery)
	// ErrRecordUntrusted refuses a release record whose signature, pin bundle or bound runtime does not verify.
	ErrRecordUntrusted = errors.New("the release record is not trusted, so nothing was changed in the cloud; " +
		"delete .baori/releases and " + Recovery)
	// ErrNotAdditive refuses a kept image whose runtime predates a non-additive run database migration.
	ErrNotAdditive = errors.New("the kept image's runtime predates a run database migration that is not additive, " +
		"and rollback never restores data, so " + Recovery)
	// ErrRecordFields refuses a release whose digest fields differ from what its signed parts hold.
	ErrRecordFields = errors.New("a release in the record names a digest its signed payload does not")
	// ErrBadRecordName refuses a target or environment that cannot name a record file.
	ErrBadRecordName = errors.New("the target and environment must be lowercase letters, digits and dashes")
)

var recordName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// PinImage is one image of a kept pin bundle: repository@sha256:<64 hex>, and its payload and signature as base64.
type PinImage struct {
	Image     string `json:"image"`
	Payload   []byte `json:"payload"`
	Signature []byte `json:"signature"`
}

// Migration is the run database migration level a release ran with, and whether the step that brought it was not
// additive.
type Migration struct {
	Level    int  `json:"level"`
	Breaking bool `json:"breaking"`
}

// Kept is one deployed release: the customer-signed agent image and the release-signed pin bundle it ran with. The
// signature is the text the signature file holds. The record's own public key is never read: the customer key
// comes from Trust.
type Kept struct {
	Image         string     `json:"image"`
	Digest        string     `json:"digest"`
	RuntimeDigest string     `json:"runtimeDigest"`
	Payload       []byte     `json:"payload"`
	Signature     string     `json:"signature"`
	PinBundle     PinImage   `json:"pinBundle"`
	Migration     *Migration `json:"migration"`
}

// Record is .baori/releases/<target>-<environment>.json, newest release first. Live is the digest now deployed and
// RollbackTo the digest a rollback goes to, null when none is kept. Rollback never rewrites it.
type Record struct {
	Version     int     `json:"version"`
	Target      string  `json:"target"`
	Environment string  `json:"environment"`
	Live        string  `json:"live"`
	RollbackTo  *string `json:"rollbackTo"`
	Releases    []Kept  `json:"releases"`
}

// Trust is what a record is checked with: the customer's key and Baori's release key, and the customer repository
// the images must be in, empty for any.
type Trust struct {
	Customer, Release cryptojob.PublicKey
	Repository        string
}

// Chosen is the kept release a verified record gives: the agent image and the runtime digest it binds.
type Chosen struct {
	Image   drivers.ImageRef
	Runtime string
}

// ReadRecord reads the record of target and environment under project. A missing record is nothing kept.
func ReadRecord(project, target, environment string) (Record, error) {
	if !recordName.MatchString(target) || !recordName.MatchString(environment) {
		return Record{}, ErrBadRecordName
	}
	file, err := os.Open(filepath.Join(filepath.Clean(project), ReleasesDir, target+"-"+environment+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return Record{}, ErrNothingKept
	}
	if err != nil {
		return Record{}, fmt.Errorf("%w: the file cannot be opened", ErrRecordUntrusted)
	}
	defer func() { _ = file.Close() }()
	raw, err := io.ReadAll(io.LimitReader(file, maxRecordBytes+1))
	var record Record
	if err != nil || len(raw) > maxRecordBytes || json.Unmarshal(raw, &record) != nil {
		return Record{}, fmt.Errorf("%w: the file is not readable", ErrRecordUntrusted)
	}
	return record, nil
}

// Pick re-verifies every release in the record before the caller touches the cloud, then gives the release
// RollbackTo names. It is refused when a release fails the customer signature, the release-signed pin bundle or the
// bound runtime digest, when no release is named or held, or when a newer release brought a migration that is not
// additive.
func Pick(record Record, trust Trust) (Chosen, error) {
	chosen := make([]Chosen, 0, len(record.Releases))
	for i, release := range record.Releases {
		one, err := release.verified(trust)
		if err != nil {
			return Chosen{}, fmt.Errorf("%w: release %d: %w", ErrRecordUntrusted, i, err)
		}
		chosen = append(chosen, one)
	}
	if record.RollbackTo == nil {
		return Chosen{}, ErrNothingKept
	}
	at := slices.IndexFunc(chosen, func(one Chosen) bool { return one.Image.Digest == *record.RollbackTo })
	if at < 0 {
		return Chosen{}, ErrNothingKept
	}
	for _, newer := range record.Releases[:at] {
		if newer.Migration != nil && newer.Migration.Breaking {
			return Chosen{}, ErrNotAdditive
		}
	}
	return chosen[at], nil
}

func (k Kept) verified(trust Trust) (Chosen, error) {
	repository, digest, err := imagesig.ParseRef(k.Image)
	if err != nil {
		return Chosen{}, fmt.Errorf("the agent image is not named by digest: %w", err)
	}
	image := drivers.ImageRef{
		Repository: repository, Digest: digest, Payload: k.Payload, Signature: []byte(k.Signature),
	}
	runtime, err := CheckPinned(Signed{Image: image, Key: trust.Customer}, k.PinBundle, trust)
	if err != nil {
		return Chosen{}, err
	}
	if k.Digest != digest || k.RuntimeDigest != runtime {
		return Chosen{}, ErrRecordFields
	}
	return Chosen{Image: image, Runtime: runtime}, nil
}

// CheckPinned is the check a rollback runs before any cloud call: the pin bundle verifies with Baori's release key,
// then the agent image verifies with the customer key and binds the runtime digest of that bundle. It gives that
// runtime digest. Trust.Customer is not read; s carries the customer key.
func CheckPinned(s Signed, bundle PinImage, trust Trust) (string, error) {
	runtime, err := bundle.check(trust.Release)
	if err != nil {
		return "", fmt.Errorf("the pin bundle: %w", err)
	}
	if err := Check(s, runtime, trust.Repository); err != nil {
		return "", err
	}
	return runtime, nil
}

func (p PinImage) check(key cryptojob.PublicKey) (string, error) {
	repository, digest, err := imagesig.ParseRef(p.Image)
	if err != nil {
		return "", fmt.Errorf("the image is not named by digest: %w", err)
	}
	if err := imagesig.CheckImage(key, repository, digest, p.Payload, p.Signature); err != nil {
		return "", fmt.Errorf("the signature does not verify with Baori's release key: %w", err)
	}
	return digest, nil
}
