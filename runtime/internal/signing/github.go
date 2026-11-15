package signing

import (
	"crypto/hmac"
	"encoding/hex"
	"strings"
)

// GitHubSignatureHeader is the one header the github scheme reads. The SHA-1 X-Hub-Signature is never read.
const GitHubSignatureHeader = "X-Hub-Signature-256"

// verifyGitHub reads X-Hub-Signature-256 as sha256= then the hex HMAC-SHA256 of the raw body with the webhook secret,
// compared in constant time. GitHub signs no timestamp, so none is read; a repeat is refused by its delivery id.
func verifyGitHub(r Request) error {
	signature, found := strings.CutPrefix(r.Header.Get(GitHubSignatureHeader), "sha256=")
	got, err := hex.DecodeString(signature)
	if !found || err != nil || len(got) == 0 {
		return ErrRefused
	}
	if !hmac.Equal(got, sign(r.Secret, r.Body)) {
		return ErrRefused
	}
	return nil
}
