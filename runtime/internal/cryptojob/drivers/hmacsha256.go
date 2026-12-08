package drivers

import (
	"crypto/hmac"
	"crypto/sha256"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/driver"
)

//nolint:gochecknoinits // FR-46: drivers register from init
func init() { driver.Register(HMACSHA256{}) }

// HMACSHA256 is hmac-sha256, used by the mac and keyedDigest jobs.
type HMACSHA256 struct{}

// Name is the suite name.
func (HMACSHA256) Name() string { return "hmac-sha256" }

// MAC returns HMAC-SHA256(key, msg).
func (HMACSHA256) MAC(key, msg []byte) []byte {
	m := hmac.New(sha256.New, key)
	m.Write(msg)
	return m.Sum(nil)
}
