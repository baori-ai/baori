package builder

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// The builder codes of FR-14.
const (
	CodeSandboxMissing = "builder-sandbox-missing"
	CodeBusy           = chain.CodeBuilderBusy
	CodeTimeout        = "builder-timeout"
	CodeQuota          = "builder-quota"
	CodeHostRefused    = "builder-host-refused"
	CodeEnvRead        = "builder-env-read"
	CodeSecretRead     = "builder-secret-read"
	CodeDiskLow        = "builder-disk-low"
	CodeScratchFull    = "builder-scratch-full"
	CodeFailed         = "builder-failed"
)

// Failure is a build the builder refused or that failed, with its builder code. A build that reached a host other
// than the registry names that host. Under errors.As it is also the egret.Refusal of its code, so apply counts it
// under release.
type Failure struct {
	Code     string
	Host     string
	Registry string
}

// Error is the code's sentence; a refused host is named with the registry the build may reach and the fix.
func (f *Failure) Error() string {
	if f.Code == CodeHostRefused && f.Host != "" {
		return fmt.Sprintf("The build reached %s, which is not the package registry %s; resolve every dependency "+
			"in the lockfile from %s, then release again.", f.Host, f.Registry, f.Registry)
	}
	return chain.Sentence(f.Code)
}

// Unwrap gives the named refusal of the code.
func (f *Failure) Unwrap() error {
	return chain.Refuse(f.Code)
}

func failed(code string) *Failure {
	return &Failure{Code: code}
}

// canaries are the two values a build is given so a read of either shows in what it wrote: one set on every BAORI_*
// name, one in the planted secret file.
type canaries struct {
	env    string
	secret string
}

func newCanaries() (canaries, error) {
	words := [2]string{}
	for i := range words {
		random := make([]byte, 16)
		if _, err := rand.Read(random); err != nil {
			return canaries{}, fmt.Errorf("builder: making a canary: %w", err)
		}
		words[i] = "baori-canary-" + hex.EncodeToString(random)
	}
	return canaries{env: words[0], secret: words[1]}, nil
}

// caught gives the code of the first canary found in any of the texts: the secret before the environment.
func (c canaries) caught(texts ...[]byte) (string, bool) {
	for _, text := range texts {
		if bytes.Contains(text, []byte(c.secret)) {
			return CodeSecretRead, true
		}
	}
	for _, text := range texts {
		if bytes.Contains(text, []byte(c.env)) {
			return CodeEnvRead, true
		}
	}
	return "", false
}
