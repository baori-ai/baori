package erase

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// The time rules of an erase request, as the run-log read and the rollback: it is used at most requestLife after it
// was issued, with requestSkew of clock difference either way.
const (
	requestLife = 5 * time.Minute
	requestSkew = 5 * time.Second
)

// bundleBody reads the body as an erase request bundle: plain JSON or a bundle with no signature is erase-unsigned,
// another media type wrong-media-type, and anything that is not a bundle of an erase request bad-bundle.
func bundleBody(r *http.Request) ([]byte, string) {
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	raw, err := io.ReadAll(r.Body)
	switch {
	case chain.IsTooLarge(err):
		return nil, chain.CodeBodyTooLarge
	case err != nil:
		return nil, chain.CodeBadBundle
	case strings.EqualFold(media, "application/json") || unsigned(raw):
		return nil, CodeUnsigned
	case !strings.EqualFold(media, dsse.BundleMediaType):
		return nil, chain.CodeWrongMediaType
	}
	envelope, err := dsse.EnvelopeOfBundle(raw)
	if err != nil || envelope.PayloadType != string(dsse.PayloadTypeEraseRequest) {
		return nil, chain.CodeBadBundle
	}
	return raw, ""
}

// unsigned reports whether a bundle carries no signature at all, so it is told apart from a malformed one.
func unsigned(raw []byte) bool { return chain.UnsignedBundle(raw) }

// verify checks the bundle's signatures under the keys allowed to erase on the environment, presence keys alone on
// production: a signature that names an allowed key and does not hold is erase-unsigned, no allowed key is
// erase-not-allowed.
func verify(bundle []byte, policy contract.TrustPolicy, environment string) ([]byte, []string, string) {
	return chain.VerifyScoped(bundle, policy, environment, string(dsse.PayloadTypeEraseRequest), chain.ScopedRefusals{
		Unsigned: CodeUnsigned, NotAllowed: CodeNotAllowed,
	})
}

// inWindow reports whether a request issued at this time may still be used at now, and gives the time until which
// its nonce must be held.
func inWindow(issuedAt contract.UtcTime, now time.Time) (time.Time, bool) {
	issued, err := time.Parse(time.RFC3339Nano, string(issuedAt))
	if err != nil || issued.After(now.Add(requestSkew)) || now.After(issued.Add(requestLife+requestSkew)) {
		return time.Time{}, false
	}
	return issued.Add(requestLife + requestSkew), true
}

// checker is the writer contract checker, compiled once; checking takes a lock, as the compiler behind it is not safe
// for use by many requests at once.
var (
	checker = sync.OnceValues(func() (*contract.Checker, error) { //nolint:gochecknoglobals // compiled once
		return contract.New(contract.Writer)
	})
	checkerMu sync.Mutex //nolint:gochecknoglobals // guards checker
)

// shaped checks raw JSON against a contract.
func shaped(name string, raw []byte) bool {
	c, err := checker()
	if err != nil {
		return false
	}
	checkerMu.Lock()
	defer checkerMu.Unlock()
	return c.CheckBytes(name, "", raw) == nil
}

// requestOf checks a verified payload against erase-request.json and decodes it, refusing an unknown field.
func requestOf(payload []byte) (contract.EraseRequest, bool) {
	if !shaped("erase-request", payload) {
		return contract.EraseRequest{}, false
	}
	var request contract.EraseRequest
	decoder := json.NewDecoder(strings.NewReader(string(payload)))
	decoder.DisallowUnknownFields()
	return request, decoder.Decode(&request) == nil
}
