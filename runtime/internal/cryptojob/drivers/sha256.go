package drivers

import (
	"crypto/sha256"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/driver"
)

//nolint:gochecknoinits // FR-46: drivers register from init
func init() { driver.Register(SHA256{}) }

// SHA256 is sha256, the digest job.
type SHA256 struct{}

// Name is the suite name.
func (SHA256) Name() string { return "sha256" }

// Digest returns SHA-256(msg).
func (SHA256) Digest(msg []byte) []byte {
	sum := sha256.Sum256(msg)
	return sum[:]
}
