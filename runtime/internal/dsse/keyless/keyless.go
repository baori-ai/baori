// Package keyless verifies keyless Sigstore DSSE bundles offline, against the trusted root in force and a pinned
// signer identity. It is the only importer of sigstore-go. The checks run in this order: the shape
// (malformed-envelope, jws-refused), the payload type, the trusted root expiry on the injected clock, the Sigstore
// checks (changed-bytes when the envelope signature does not cover the bytes, else wrong-key), then the identity:
// issuer, subject URI and every pinned claim other than Fulcio 1.15 and 1.17 (identity-mismatch), then a pin without
// 1.15 and 1.17 or a differing 1.15 or 1.17 (identity-name-only). Nothing matches by prefix or pattern, and no check
// makes a network call.
package keyless

import (
	"crypto/x509"
	"encoding/asn1"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sigstore/sigstore-go/pkg/bundle"
	"github.com/sigstore/sigstore-go/pkg/fulcio/certificate"
	"github.com/sigstore/sigstore-go/pkg/verify"

	"github.com/baori-ai/baori/runtime/internal/dsse"
)

// The Fulcio OIDs a pin must name, so a signer never matches by repository or owner name alone.
const (
	SourceRepositoryIdentifier      = "1.3.6.1.4.1.57264.1.15"
	SourceRepositoryOwnerIdentifier = "1.3.6.1.4.1.57264.1.17"
)

// fulcioPrefix is the arc of the Fulcio certificate extensions; the legacy ones, .1 to .6, hold raw text.
const fulcioPrefix = "1.3.6.1.4.1.57264.1."

// Identity is the pinned keyless signer: the OIDC issuer, the certificate subject URI and exact claim values keyed by
// Fulcio OID, including 1.3.6.1.4.1.57264.1.15 and 1.3.6.1.4.1.57264.1.17.
type Identity struct {
	Issuer     string
	SubjectURI string
	Claims     map[string]string
}

// Verifier checks keyless bundles against one trusted root and one pinned identity.
type Verifier struct {
	root *TrustedRoot
	id   Identity
	now  func() time.Time
}

// NewVerifier returns a verifier for the root in force and the pinned identity. now is the clock the root expiry is
// checked on; nil means time.Now.
func NewVerifier(root *TrustedRoot, id Identity, now func() time.Time) *Verifier {
	if now == nil {
		now = time.Now
	}
	return &Verifier{root: root, id: id, now: now}
}

// Verify checks a Sigstore bundle carrying a DSSE envelope and returns the exact payload bytes only after every check
// passes, or a *dsse.Refusal and no bytes.
func (v *Verifier) Verify(raw []byte, want dsse.PayloadType) ([]byte, error) {
	b, refusal := readBundle(raw)
	if refusal != nil {
		return nil, refusal
	}
	env := b.GetDsseEnvelope()
	if env.GetPayloadType() != string(want) {
		return nil, dsse.Refuse(dsse.CodeWrongPayloadType)
	}
	if v.root == nil || v.root.Expired(v.now()) {
		return nil, dsse.Refuse(dsse.CodeTrustedRootExpired)
	}
	signer, refusal := v.verifySigstore(b)
	if refusal != nil {
		return nil, refusal
	}
	if code := matchIdentity(v.id, signer); code != "" {
		return nil, dsse.Refuse(code)
	}
	if !json.Valid(env.GetPayload()) {
		return nil, dsse.Refuse(dsse.CodeMalformedEnvelope)
	}
	return append([]byte(nil), env.GetPayload()...), nil
}

func readBundle(raw []byte) (*bundle.Bundle, *dsse.Refusal) {
	if !utf8.Valid(raw) {
		return nil, dsse.Refuse(dsse.CodeMalformedEnvelope)
	}
	if dsse.IsCompactJWS(string(raw)) {
		return nil, dsse.Refuse(dsse.CodeJWSRefused)
	}
	var b bundle.Bundle
	if err := b.UnmarshalJSON(raw); err != nil || b.Bundle == nil || b.GetDsseEnvelope() == nil {
		return nil, dsse.Refuse(dsse.CodeMalformedEnvelope)
	}
	return &b, nil
}

// signerOf is what identity matching reads of a verified signer.
type signerOf struct {
	summary certificate.Summary
	claims  map[string]string
}

// verifySigstore runs the offline Sigstore checks: the transparency log entry, the certificate chain to the trusted
// Fulcio root at the log's integrated time, the certificate timestamps and the envelope signature.
func (v *Verifier) verifySigstore(b *bundle.Bundle) (signerOf, *dsse.Refusal) {
	content, err := b.VerificationContent()
	if err != nil || content.Certificate() == nil {
		return signerOf{}, dsse.Refuse(dsse.CodeWrongKey)
	}
	leaf := content.Certificate()
	if !envelopeSignedByLeaf(b, leaf) {
		return signerOf{}, dsse.Refuse(dsse.CodeChangedBytes)
	}
	verifier, err := verify.NewVerifier(v.root.sigstore, verify.WithTransparencyLog(1),
		verify.WithObserverTimestamps(1), verify.WithSignedCertificateTimestamps(1))
	if err != nil {
		return signerOf{}, dsse.Refuse(dsse.CodeTrustedRootExpired)
	}
	policy := verify.NewPolicy(verify.WithoutArtifactUnsafe(), verify.WithoutIdentitiesUnsafe())
	result, err := verifier.Verify(b, policy)
	if err != nil || result.Signature == nil || result.Signature.Certificate == nil {
		return signerOf{}, dsse.Refuse(dsse.CodeWrongKey)
	}
	return signerOf{summary: *result.Signature.Certificate, claims: claimsOf(leaf)}, nil
}

// envelopeSignedByLeaf reports whether the envelope's one signature covers its PAE bytes under the certificate key.
// It only tells changed bytes from a wrong key; sigstore-go still checks the signature and the chain.
func envelopeSignedByLeaf(b *bundle.Bundle, leaf *x509.Certificate) bool {
	env := b.GetDsseEnvelope()
	if len(env.GetSignatures()) != 1 {
		return false
	}
	key := dsse.Key{Scheme: dsse.SchemeECDSAP256SHA256, Public: leaf.PublicKey}
	if !dsse.Fits(key.Public, key.Scheme) {
		key.Scheme = dsse.SchemeRSAPKCS1v15SHA256
	}
	return dsse.VerifyUnder(key, dsse.PAE(env.GetPayloadType(), env.GetPayload()), env.GetSignatures()[0].GetSig())
}

// claimsOf reads the Fulcio claims of a certificate by OID: the legacy ones are raw text, later ones a DER UTF8String.
func claimsOf(cert *x509.Certificate) map[string]string {
	claims := map[string]string{}
	for _, ext := range cert.Extensions {
		oid := ext.Id.String()
		suffix, ok := strings.CutPrefix(oid, fulcioPrefix)
		if !ok {
			continue
		}
		if len(suffix) == 1 && suffix >= "1" && suffix <= "6" {
			claims[oid] = string(ext.Value)
			continue
		}
		var text string
		if rest, err := asn1.UnmarshalWithParams(ext.Value, &text, "utf8"); err == nil && len(rest) == 0 {
			claims[oid] = text
		}
	}
	return claims
}

// matchIdentity matches the signer to the pin exactly and returns the refusal code, or "" when it matches.
func matchIdentity(pin Identity, signer signerOf) dsse.Code {
	if pin.Issuer == "" || signer.summary.Issuer != pin.Issuer ||
		signer.summary.SubjectAlternativeName != pin.SubjectURI || !claimsMatch(pin, signer, false) {
		return dsse.CodeIdentityMismatch
	}
	if !claimsMatch(pin, signer, true) {
		return dsse.CodeIdentityNameOnly
	}
	return ""
}

// claimsMatch compares the pinned claims to the signer's, exactly: with ids false every claim other than 1.15 and
// 1.17, with ids true only 1.15 and 1.17, which the pin must name.
func claimsMatch(pin Identity, signer signerOf, ids bool) bool {
	if ids {
		for _, oid := range []string{SourceRepositoryIdentifier, SourceRepositoryOwnerIdentifier} {
			if _, pinned := pin.Claims[oid]; !pinned {
				return false
			}
		}
	}
	for oid, value := range pin.Claims {
		isID := oid == SourceRepositoryIdentifier || oid == SourceRepositoryOwnerIdentifier
		if got, ok := signer.claims[oid]; isID == ids && (!ok || got != value) {
			return false
		}
	}
	return true
}

func codeOf(err error) dsse.Code {
	var refusal *dsse.Refusal
	if errors.As(err, &refusal) {
		return refusal.Code
	}
	return dsse.CodeMalformedEnvelope
}
