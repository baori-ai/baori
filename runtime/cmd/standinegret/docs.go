package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

// The modes the stand-in's next sync replies are in: no documents, a good newer document, one signed by a key that is
// not pinned, one signed by a rotated-out key, one older than the last good, one at the same sequence, one naming an
// action off the list, and the first good reply captured and replayed byte for byte.
const (
	modeNone           = "none"
	modeGood           = "good"
	modeWrongSignature = "wrong-signature"
	modeRotatedOut     = "rotated-out"
	modeOlder          = "older"
	modeReplay         = "replay"
	modeOffList        = "off-list"
	modeCaptured       = "captured"
)

// pinnedKid is the key id the connector pins the stand-in's document key under; retiredKid is a rotated-out one.
const (
	pinnedKid  = "egret-1"
	retiredKid = "egret-0"
)

// image is the signed image the good documents name: the digest, its registry, and the cosign payload and signature.
type image struct {
	digest, registry, payload, signature string
}

// documents makes the signed desired-state documents for each mode over the pinned key, with a sequence that only
// moves forward, and remembers the last good one.
type documents struct {
	key         *ecdsa.PrivateKey
	stranger    *ecdsa.PrivateKey
	retired     *ecdsa.PrivateKey
	environment string
	image       image
	base        int64
	issued      int64
	lastGood    int64
	goods       int
	now         func() time.Time
}

func newDocuments(key *ecdsa.PrivateKey, environment string, img image, now func() time.Time) *documents {
	stranger, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	retired, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	start := now().Unix()
	return &documents{
		key: key, stranger: stranger, retired: retired, environment: environment, image: img,
		base: start, issued: start, now: now,
	}
}

// forMode makes the one document a mode's replies carry, and the config version it names.
func (d *documents) forMode(mode string) (string, string, error) {
	switch mode {
	case modeGood:
		d.goods++
		d.lastGood = d.next()
		config := "c" + itoa(d.goods)
		token, err := d.sign(d.key, pinnedKid, d.desired(d.lastGood, config, goodActions()))
		return token, config, err
	case modeWrongSignature:
		token, err := d.sign(d.stranger, pinnedKid, d.desired(d.next(), "wrong", goodActions()))
		return token, "wrong", err
	case modeRotatedOut:
		token, err := d.sign(d.retired, retiredKid, d.desired(d.next(), "retired", goodActions()))
		return token, "retired", err
	case modeOlder:
		token, err := d.sign(d.key, pinnedKid, d.desired(d.lastGood-1, "older", goodActions()))
		return token, "older", err
	case modeReplay:
		token, err := d.sign(d.key, pinnedKid, d.desired(d.lastGood, "replay", goodActions()))
		return token, "replay", err
	case modeOffList:
		actions := []egret.Action{egret.ActionWriteConfig, egret.Action("shell"), egret.ActionReport}
		token, err := d.sign(d.key, pinnedKid, d.desired(d.next(), "offlist", actions))
		return token, "offlist", err
	default:
		return "", "", nil
	}
}

func goodActions() []egret.Action {
	return []egret.Action{egret.ActionVerifyImage, egret.ActionWriteConfig, egret.ActionHealth, egret.ActionReport}
}

func (d *documents) next() int64 {
	d.issued++
	return d.issued
}

func (d *documents) desired(issued int64, config string, actions []egret.Action) egret.DesiredState {
	now := d.now()
	return egret.DesiredState{
		Environment: d.environment, ImageDigest: d.image.digest, Registry: d.image.registry,
		ImageSignature: d.image.signature, ImagePayload: d.image.payload, ProjectionHash: "p1",
		ConfigVersion: config, PolicyVersion: "policy-1", SnapshotVersion: "s1", CompanyState: "active",
		Actions: actions, IssuedAt: issued, Expires: now.Add(time.Hour).Unix(), NotBefore: now.Add(-time.Hour).Unix(),
		ContractVersion: egret.ContractVersion,
	}
}

func (d *documents) sign(key *ecdsa.PrivateKey, kid string, claims egret.DesiredState) (string, error) {
	return signing.SignJWT(key, kid, claims)
}

// replyBody is the sync reply for a document: the interval, the document and the contract version.
func replyBody(token string) []byte {
	reply := egret.Reply{IntervalSeconds: 1, Desired: token, ContractVersion: egret.ContractVersion}
	body, _ := json.Marshal(reply)
	return body
}

func itoa(n int) string {
	data, _ := json.Marshal(n)
	return string(data)
}
