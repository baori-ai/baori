package builder

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"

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
	// CodeHostReachable is the build refused because the host answers from the build network (OQ13).
	CodeHostReachable = "builder-host-reachable"
)

// Failure is a build the builder refused or that failed, with its builder code. A build that reached a host other
// than the registry names that host; one whose fetch the registry left unanswered says so. Under errors.As it is
// also the egret.Refusal of its code, so apply counts it under release.
type Failure struct {
	Code       string
	Host       string
	Registry   string
	Unanswered bool
}

// Error is the code's sentence; a refused host is named with the registry the build may reach and the fix.
func (f *Failure) Error() string {
	if f.Code == CodeHostRefused && f.Unanswered {
		return fmt.Sprintf("The package registry %s did not answer the build's proxy, or answered with a certificate "+
			"the system does not trust, so the build could not fetch %s; check that the connector reaches the "+
			"registry, then release again.", f.Registry, f.Host)
	}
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

// caught gives the code of the first canary found in any of the texts, as written or in a common disguise: reversed,
// in hex, or in base64 of either alphabet at any of its three alignments. The secret is looked for before the
// environment. Detection is a tripwire, not a wall: the values are fake, so a build that hides a read better still
// reaches nothing real.
func (c canaries) caught(texts ...[]byte) (string, bool) {
	for _, mark := range []struct{ value, code string }{{c.secret, CodeSecretRead}, {c.env, CodeEnvRead}} {
		if mark.value == "" {
			continue
		}
		forms := disguises(mark.value)
		for _, text := range texts {
			for _, form := range forms {
				if bytes.Contains(text, form) {
					return mark.code, true
				}
			}
		}
	}
	return "", false
}

// disguises is a value as written, reversed, in hex, and the base64 characters of it that do not depend on the bytes
// around it, at each of the three alignments, in the standard and the URL alphabet.
func disguises(value string) [][]byte {
	reversed := []byte(value)
	slices.Reverse(reversed)
	forms := [][]byte{[]byte(value), reversed, []byte(hex.EncodeToString([]byte(value)))}
	for pad := range 3 {
		encoded := base64.StdEncoding.EncodeToString(append(make([]byte, pad), value...))
		inner := encoded[(pad*8+5)/6 : ((pad+len(value))*8)/6]
		url := strings.NewReplacer("+", "-", "/", "_").Replace(inner)
		forms = append(forms, []byte(inner), []byte(url))
	}
	return forms
}
