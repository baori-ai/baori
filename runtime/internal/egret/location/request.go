package location

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// The life of a location request: it expires at most 300 seconds after issued_at, and the server allows 5 seconds of
// clock skew either way (location-request.json).
const (
	requestLife = 300 * time.Second
	requestSkew = 5 * time.Second
)

// signed is one verified location request: the document, the digest of its payload and who signed it.
type signed struct {
	doc    contract.LocationRequest
	digest string
	by     seams.SignedBy
}

// read reads and verifies the signed location request in the body, or gives the refusal code. A body that does not
// read, is not a Sigstore bundle of the location-request payload type, or carries no signature is bad-bundle (an
// unsigned caller); a signature no key of the current trust policy made is signer-not-trusted; a document that is not
// a location request, or names a key, a secret or any field the contract does not know, is bad-bundle.
func read(r *http.Request, signers seams.PolicySigners) (signed, string) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		if chain.IsTooLarge(err) {
			return signed{}, chain.CodeBodyTooLarge
		}
		return signed{}, chain.CodeBadBundle
	}
	payload, ok := signedPayload(raw)
	if !ok {
		return signed{}, chain.CodeBadBundle
	}
	if signers == nil {
		return signed{}, chain.CodeSignerNotTrusted
	}
	by, err := signers(r.Context(), raw, dsse.PayloadTypeLocationRequest)
	if err != nil {
		return signed{}, signerCode(err)
	}
	var doc contract.LocationRequest
	if !shaped(payload) || !strict(payload, &doc) {
		return signed{}, chain.CodeBadBundle
	}
	return signed{doc: doc, digest: digestOf(payload), by: by}, ""
}

// signedPayload reads the payload of a Sigstore bundle of the location-request payload type that carries at least one
// signature, before the signature is verified.
func signedPayload(bundle []byte) ([]byte, bool) {
	envelope, err := dsse.EnvelopeOfBundle(bundle)
	if err != nil || envelope.PayloadType != string(dsse.PayloadTypeLocationRequest) || len(envelope.Signatures) == 0 {
		return nil, false
	}
	return dsse.StrictBase64(envelope.Payload)
}

// signerCode is the refusal of a signature check that failed: signer-not-trusted for a named refusal, and
// state-not-writable when the policy in force could not be read.
func signerCode(err error) string {
	var refusal egret.Refusal
	if errors.As(err, &refusal) {
		return chain.CodeSignerNotTrusted
	}
	return chain.CodeStateNotWritable
}

// inWindow reports whether a request is inside its life: issued no later than now plus the skew, not yet past its
// expiry plus the skew, and never living longer than 300 seconds.
func inWindow(doc contract.LocationRequest, now time.Time) bool {
	issued, issuedErr := time.Parse(time.RFC3339Nano, string(doc.IssuedAt))
	expires, expiresErr := time.Parse(time.RFC3339Nano, string(doc.ExpiresAt))
	switch {
	case issuedErr != nil || expiresErr != nil:
		return false
	case !expires.After(issued) || expires.Sub(issued) > requestLife:
		return false
	case issued.After(now.Add(requestSkew)) || now.After(expires.Add(requestSkew)):
		return false
	}
	return true
}

// expiry is the time after which a request is refused as expired whatever else, the time its replay mark may go.
func expiry(doc contract.LocationRequest) time.Time {
	expires, err := time.Parse(time.RFC3339Nano, string(doc.ExpiresAt))
	if err != nil {
		return time.Time{}
	}
	return expires.Add(requestSkew)
}

// named gives the environment of the request with a name, and whether the request names it.
func named(doc contract.LocationRequest, name string) (contract.LocationRequestLocationEnvironmentDef, bool) {
	for _, environment := range doc.Environments {
		if environment.Name == name {
			return environment, true
		}
	}
	return contract.LocationRequestLocationEnvironmentDef{}, false
}

// digestOf is the sha256 digest of the signed payload, the digest the audit names.
func digestOf(payload []byte) string {
	sum := sha256.Sum256(payload)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// mediaIs reports whether a Content-Type header names the Sigstore bundle media type.
func mediaIs(header string) bool {
	media, _, err := mime.ParseMediaType(header)
	return err == nil && strings.EqualFold(media, dsse.BundleMediaType)
}

// checker is the writer contract checker the requests are validated with, compiled once. Checking takes a lock, as
// the compiler behind it is not safe for use by many requests at once.
var (
	checker = sync.OnceValues(func() (*contract.Checker, error) { //nolint:gochecknoglobals // compiled once
		return contract.New(contract.Writer)
	})
	checkerMu sync.Mutex //nolint:gochecknoglobals // guards checker
)

// shaped checks a payload against location-request.json, which refuses a key-named field by its property names.
func shaped(payload []byte) bool {
	c, err := checker()
	if err != nil {
		return false
	}
	checkerMu.Lock()
	defer checkerMu.Unlock()
	return c.CheckBytes("location-request", "", payload) == nil
}

// strict decodes raw JSON into a value, refusing an unknown field.
func strict(raw []byte, into any) bool {
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	return decoder.Decode(into) == nil
}
