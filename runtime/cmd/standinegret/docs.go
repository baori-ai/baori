package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/dsse/keyless"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

// The modes the stand-in's next sync replies are in: no documents, a good newer document, one signed by a key that is
// not pinned, one signed by a rotated-out key, one whose sequence is not above the last good, one reusing the last
// good document's nonce with a higher sequence, one naming an action off the list, the first good reply captured and
// replayed byte for byte, and a desired state sent as a compact JWS as an Egret not yet on DSSE would.
const (
	modeNone           = "none"
	modeGood           = "good"
	modeWrongSignature = "wrong-signature"
	modeRotatedOut     = "rotated-out"
	modeOlder          = "older"
	modeReplay         = "replay"
	modeOffList        = "off-list"
	modeCaptured       = "captured"
	modeJWS            = "jws"
)

// pinnedKid is the key id the connector pins the stand-in's document key under; retiredKid is a rotated-out one.
const (
	pinnedKid  = "egret-1"
	retiredKid = "egret-0"
)

// The stand-in release every desired state names: its target platform and the media type of its Sigstore bundle.
const (
	targetPlatform  = "linux/amd64"
	bundleMediaType = "application/vnd.dev.sigstore.bundle.v0.3+json"
)

// image is the signed image the good documents name: the digest, its registry, and the cosign payload and signature.
type image struct {
	digest, registry, payload, signature string
}

// documents makes the DSSE desired-state envelopes for each mode with fresh freshness inside the signed bytes and a
// sequence that only moves forward, and remembers the freshness of the last good one.
type documents struct {
	key           *ecdsa.PrivateKey
	signer        dsse.Signer
	stranger      dsse.Signer
	retired       dsse.Signer
	environment   string
	image         image
	policy        egret.TrustPolicyRef
	root          egret.RootRef
	releaseDigest string
	heldRelease   string
	bundleRef     string
	issued        int64
	lastGood      egret.Freshness
	goods         int
	now           func() time.Time
}

func newDocuments(key *ecdsa.PrivateKey, environment string, img image, now func() time.Time) (*documents, error) {
	signer, err := dsse.NewSigner(pinnedKid, dsse.SchemeECDSAP256SHA256, key)
	if err != nil {
		return nil, err
	}
	stranger, strangerErr := freshSigner(pinnedKid)
	retired, retiredErr := freshSigner(retiredKid)
	if err := errors.Join(strangerErr, retiredErr); err != nil {
		return nil, err
	}
	return &documents{
		key: key, signer: signer, stranger: stranger, retired: retired, environment: environment, image: img,
		policy: trustPolicyRef(trustPolicyPayload(now())), root: shippedRoot(), issued: now().Unix(), now: now,
	}, nil
}

// freshSigner is a signer under a key id over a key nobody pinned.
func freshSigner(kid string) (dsse.Signer, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	return dsse.NewSigner(kid, dsse.SchemeECDSAP256SHA256, key)
}

// trustPolicyPayload is the stand-in's trust policy, built only to name it: a desired state carries its digest and
// sequence and never the policy.
func trustPolicyPayload(now time.Time) []byte {
	payload, _ := json.Marshal(map[string]string{"issued_at": now.UTC().Format(time.RFC3339), "issuer": "stand-in"})
	return payload
}

// trustPolicyRef is the digest of a trust policy's exact payload bytes and the sequence the stand-in holds it at.
func trustPolicyRef(payload []byte) egret.TrustPolicyRef {
	return egret.TrustPolicyRef{Digest: digestOf(payload), Sequence: 1}
}

// shippedRoot names the trusted root this build ships, so a desired state asks for no refresh.
func shippedRoot() egret.RootRef {
	root, err := keyless.Shipped()
	if err != nil {
		return egret.RootRef{}
	}
	return egret.RootRef{
		Serial: root.Serial(), ExpiresAt: root.ExpiresAt().UTC().Format(time.RFC3339), Digest: root.Digest(),
	}
}

// forMode makes the one document a mode's replies carry, and the config version it names.
func (d *documents) forMode(mode string) (string, string, error) {
	switch mode {
	case modeGood:
		d.goods++
		d.lastGood = d.fresh(d.next())
		config := "c" + strconv.Itoa(d.goods)
		envelope, err := d.sign(d.signer, d.desired(d.lastGood, config, goodActions()))
		return envelope, config, err
	case modeWrongSignature:
		envelope, err := d.sign(d.stranger, d.desired(d.fresh(d.next()), "wrong", goodActions()))
		return envelope, "wrong", err
	case modeRotatedOut:
		envelope, err := d.sign(d.retired, d.desired(d.fresh(d.next()), "retired", goodActions()))
		return envelope, "retired", err
	case modeOlder:
		envelope, err := d.sign(d.signer, d.desired(d.fresh(max(d.lastGood.Sequence-1, 1)), "older", goodActions()))
		return envelope, "older", err
	case modeReplay:
		reused := d.fresh(d.next())
		reused.Nonce = d.lastGood.Nonce
		envelope, err := d.sign(d.signer, d.desired(reused, "replay", goodActions()))
		return envelope, "replay", err
	case modeOffList:
		actions := []egret.Action{egret.ActionWriteConfig, egret.Action("shell"), egret.ActionReport}
		envelope, err := d.sign(d.signer, d.desired(d.fresh(d.next()), "offlist", actions))
		return envelope, "offlist", err
	case modeJWS:
		token, err := signing.SignJWT(d.key, pinnedKid, d.desired(d.fresh(d.next()), "jws", goodActions()))
		return token, "jws", err
	default:
		return "", "", nil
	}
}

func goodActions() []egret.Action {
	return []egret.Action{egret.ActionVerifyImage, egret.ActionWriteConfig, egret.ActionHealth, egret.ActionReport}
}

// next is the next desired-state sequence. It starts at the stand-in's start time in seconds, so a restarted stand-in
// still signs above what the connector applied.
func (d *documents) next() int64 {
	d.issued++
	return d.issued
}

// fresh is the freshness of a document issued now at a sequence, living the hour a C9 document may.
func (d *documents) fresh(sequence int64) egret.Freshness {
	return egret.NewFreshness(d.now(), egret.MaxLifetime, sequence)
}

func (d *documents) desired(fresh egret.Freshness, config string, actions []egret.Action) egret.DesiredState {
	return egret.DesiredState{
		Environment: d.environment, ReleaseDigest: d.releaseDigestFor(config),
		SigstoreBundleRef: egret.BundleRef{Digest: d.bundleDigest(), MediaType: bundleMediaType},
		TargetPlatform:    targetPlatform, TrustPolicy: d.policy, TrustedRootRef: d.root,
		ImageDigest: d.image.digest, Registry: d.image.registry, ImageSignature: d.image.signature,
		ImagePayload: d.image.payload, ProjectionHash: "p1", ConfigVersion: config, PolicyVersion: "policy-1",
		SnapshotVersion: "s1", CompanyState: "active", Actions: actions, Freshness: fresh,
		ContractVersion: egret.ContractVersion,
	}
}

func (d *documents) sign(signer dsse.Signer, document egret.DesiredState) (string, error) {
	envelope, err := egret.SignDocument(signer, dsse.PayloadTypeC9DesiredState, document)
	return string(envelope), err
}

func digestOf(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// releaseDigestFor is the release digest a desired state names: the one the test set, else the digest of the payload
// of the release bundle held, else one derived from the image and config version so each config names a different
// release.
func (d *documents) releaseDigestFor(config string) string {
	if d.releaseDigest != "" {
		return d.releaseDigest
	}
	if d.heldRelease != "" {
		return d.heldRelease
	}
	return digestOf([]byte(d.image.digest + "\n" + config))
}

// bundleDigest is the digest of the release bundle file when there is one, so the connector's check of the bundle
// against the desired state passes; else the digest of the image signature.
func (d *documents) bundleDigest() string {
	if d.bundleRef != "" {
		return d.bundleRef
	}
	return digestOf([]byte(d.image.signature))
}
