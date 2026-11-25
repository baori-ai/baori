package keyless

import (
	"crypto/sha256"
	_ "embed" // the shipped trusted root is a byte copy of the contract's trust file
	"encoding/hex"
	"encoding/json"
	"time"
	"unicode/utf8"

	"github.com/sigstore/sigstore-go/pkg/root"

	"github.com/baori-ai/baori/runtime/internal/dsse"
)

// shippedRoot is the trusted root every release ships, a byte copy of
// packages/contract/trust/sigstore-trusted-root.json.
//
//go:embed trusted-root.json
var shippedRoot []byte

// renewWithin is how long before its expiry a shipped root is due for renewal, so CI fails before it lapses.
const renewWithin = 90 * 24 * time.Hour

// TrustedRoot is one trusted root file read from its exact bytes: its serial, which only rises, its expiry, the keys
// that may sign the next root and the Sigstore trusted root that keyless checks run against.
type TrustedRoot struct {
	serial    int64
	expiresAt time.Time
	signers   []signerEntry
	sigstore  *root.TrustedRoot
	raw       []byte
}

type signerEntry struct {
	KeyID     string `json:"keyid"`
	Scheme    string `json:"scheme"`
	PublicKey string `json:"public_key"`
}

type rootFile struct {
	Serial    *int64          `json:"serial"`
	ExpiresAt *string         `json:"expires_at"`
	Signers   []signerEntry   `json:"signers"`
	Sigstore  json.RawMessage `json:"sigstore_trusted_root"`
}

// Shipped returns the trusted root this build ships.
func Shipped() (*TrustedRoot, error) {
	return LoadTrustedRoot(shippedRoot)
}

// LoadTrustedRoot reads a trusted root file from its exact bytes. A file that cannot be read is trusted-root-expired,
// so a keyless check fails closed.
func LoadTrustedRoot(raw []byte) (*TrustedRoot, error) {
	var file rootFile
	if !utf8.Valid(raw) || json.Unmarshal(raw, &file) != nil || file.Serial == nil || *file.Serial < 1 ||
		file.ExpiresAt == nil {
		return nil, dsse.Refuse(dsse.CodeTrustedRootExpired)
	}
	expires, err := time.Parse(time.RFC3339Nano, *file.ExpiresAt)
	if err != nil || expires.Location() != time.UTC {
		return nil, dsse.Refuse(dsse.CodeTrustedRootExpired)
	}
	sigstore, err := root.NewTrustedRootFromJSON(file.Sigstore)
	if err != nil {
		return nil, dsse.Refuse(dsse.CodeTrustedRootExpired)
	}
	return &TrustedRoot{
		serial: *file.Serial, expiresAt: expires, signers: file.Signers, sigstore: sigstore,
		raw: append([]byte(nil), raw...),
	}, nil
}

// Serial is the root's serial; a refresh must carry a strictly higher one.
func (r *TrustedRoot) Serial() int64 { return r.serial }

// ExpiresAt is the root's expiry; exactly at this instant the root still holds.
func (r *TrustedRoot) ExpiresAt() time.Time { return r.expiresAt }

// Bytes are the exact bytes of the root file, for the caller to persist an accepted root.
func (r *TrustedRoot) Bytes() []byte { return append([]byte(nil), r.raw...) }

// Digest is sha256:<hex> of the exact bytes of the root file, as desired state references it.
func (r *TrustedRoot) Digest() string {
	sum := sha256.Sum256(r.raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// Expired reports whether the root is past its expiry at now.
func (r *TrustedRoot) Expired(now time.Time) bool {
	return now.After(r.expiresAt)
}

// DueForRenewal reports whether the root expires within 90 days of now.
func (r *TrustedRoot) DueForRenewal(now time.Time) bool {
	return r.expiresAt.Sub(now) < renewWithin
}

// InForce returns the root in force: the persisted root unless the shipped one has a strictly higher serial. A
// persisted root is never reset to a shipped root with a lower or equal serial.
func InForce(shipped, persisted *TrustedRoot) *TrustedRoot {
	if persisted != nil && (shipped == nil || persisted.serial >= shipped.serial) {
		return persisted
	}
	return shipped
}

// Refresh offers a newer root: a c9.trusted-root DSSE envelope whose payload carries the new root file as standard
// base64 of its exact bytes in trusted_root. Not signed by a key this root names, or a serial not strictly higher, is
// trusted-root-older; an expiry not after now is trusted-root-expired. On a refusal this root stays in force; the
// caller persists an accepted root's Bytes.
func (r *TrustedRoot) Refresh(raw []byte, now time.Time) (*TrustedRoot, error) {
	payload, refusal := r.verifySigned(raw)
	if refusal != nil {
		return nil, refusal
	}
	var doc struct {
		TrustedRoot string `json:"trusted_root"`
	}
	if json.Unmarshal(payload, &doc) != nil {
		return nil, dsse.Refuse(dsse.CodeTrustedRootOlder)
	}
	file, ok := dsse.StrictBase64(doc.TrustedRoot)
	if !ok {
		return nil, dsse.Refuse(dsse.CodeTrustedRootOlder)
	}
	offered, err := LoadTrustedRoot(file)
	if err != nil || offered.serial <= r.serial {
		return nil, dsse.Refuse(dsse.CodeTrustedRootOlder)
	}
	if !offered.expiresAt.After(now) {
		return nil, dsse.Refuse(dsse.CodeTrustedRootExpired)
	}
	return offered, nil
}

// verifySigned checks the envelope under the keys this root names. A malformed envelope or a JWS keeps its code;
// every other refusal means the offer is not signed under this root, so it is trusted-root-older.
func (r *TrustedRoot) verifySigned(raw []byte) ([]byte, *dsse.Refusal) {
	keys := make([]dsse.Key, 0, len(r.signers))
	for _, s := range r.signers {
		key, err := dsse.KeyFromPEM(s.KeyID, dsse.Scheme(s.Scheme), []byte(s.PublicKey))
		if err != nil {
			return nil, dsse.Refuse(dsse.CodeTrustedRootOlder)
		}
		keys = append(keys, key)
	}
	ks, err := dsse.NewKeySet(keys...)
	if err != nil {
		return nil, dsse.Refuse(dsse.CodeTrustedRootOlder)
	}
	payload, err := dsse.NewVerifier(ks).Verify(raw, dsse.PayloadTypeC9TrustedRoot)
	if err == nil {
		return payload, nil
	}
	code := codeOf(err)
	if code == dsse.CodeMalformedEnvelope || code == dsse.CodeJWSRefused {
		return nil, dsse.Refuse(code)
	}
	return nil, dsse.Refuse(dsse.CodeTrustedRootOlder)
}
