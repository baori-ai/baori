package egret_test

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/egret"
)

// vectorKeys resolves a key id to exactly one key record, as the peer list and key store do.
type vectorKeys map[cryptojob.KeyID]cryptojob.PublicKey

const notBase64 = "%%%"

type signedRequestKit struct {
	Keys []struct {
		Kid        string `json:"kid"`
		Alg        string `json:"alg"`
		Pub        string `json:"pub"`
		Generation string `json:"generation"`
	} `json:"keys"`
	Cases []struct {
		Name       string `json:"name"`
		Want       string `json:"want"`
		Reason     string `json:"reason"`
		Agreed     string `json:"agreed"`
		Now        int64  `json:"now"`
		Body       string `json:"body"`
		SignedText string `json:"signed_text"`
		Header     string `json:"header"`
	} `json:"cases"`
}

func (k vectorKeys) ByID(id cryptojob.KeyID) (cryptojob.PublicKey, bool) {
	key, ok := k[id]
	return key, ok
}

// @obligation AC-75
// TestAC75GoVerifiesTheSignedRequestVectors runs the shared signed-request vectors (the published input for the Egret
// service) through the Go egret package: every pass vector verifies with its agreed version, its header reads and
// writes back byte for byte and its signed text is the FR-51 text, and every refused vector is refused for its reason;
// a vector with no suite field is refused as below the floor.
func TestAC75GoVerifiesTheSignedRequestVectors(t *testing.T) {
	var kit signedRequestKit
	conformance(t, "signed-request", &kit)
	keys := vectorKeysOf(t, kit)
	expect(t, len(kit.Cases) > 0, "no signed-request vectors")
	for _, c := range kit.Cases {
		sig, ok := egret.SignatureOf(http.Header{egret.HeaderSignature: {c.Header}})
		expect(t, ok, "%s: the header does not read", c.Name)
		agreed, err := egret.VerifyRequest(keys, sig, []byte(c.Body), time.Unix(c.Now, 0), nil)
		if c.Want == "pass" {
			passVector(t, c.Name, sig, agreed.String(), err, c.Agreed, c.Header, c.SignedText)
			continue
		}
		refusedVector(t, c.Name, c.Reason, err)
		if c.Reason == "clock" {
			_, err := egret.VerifyRequest(keys, sig, []byte(c.Body), time.Unix(sig.Issued, 0), nil)
			expect(t, err == nil, "%s: got %v at its own time, want only the clock refused", c.Name, err)
		}
	}
}

func vectorKeysOf(t *testing.T, kit signedRequestKit) vectorKeys {
	t.Helper()
	keys := vectorKeys{}
	for _, k := range kit.Keys {
		der, err := base64.RawURLEncoding.DecodeString(k.Pub)
		noErr(t, err)
		record, err := cryptojob.ParsePublic(k.Alg, der, k.Generation)
		noErr(t, err)
		expect(t, string(record.ID) == k.Kid, "key %s: got id %s, want the FR-43 id", k.Kid, record.ID)
		keys[record.ID] = record
	}
	return keys
}

func passVector(t *testing.T, name string, sig egret.Signature, agreed string, err error, want, header, text string) {
	t.Helper()
	written, _ := json.Marshal(sig)
	expect(t, err == nil, "%s: got %v, want it verified", name, err)
	expect(t, agreed == want, "%s: got %s, want %s", name, agreed, want)
	expect(t, string(written) == header, "%s: the header does not write back byte for byte", name)
	expect(t, signedText(sig) == text, "%s: the signed text is not the FR-51 text", name)
}

func refusedVector(t *testing.T, name, reason string, err error) {
	t.Helper()
	want := reason
	if want == "body" || want == "clock" {
		want = "body-or-clock"
	}
	is(t, err, egret.ErrRefused, name)
	expect(t, reasonOf(err) == want, "%s: got %v (%s), want refused for %s", name, err, reasonOf(err), reason)
}

// reasonOf names the check a refusal came from, as the vectors do.
func reasonOf(err error) string {
	switch {
	case errors.Is(err, cryptojob.ErrBelowFloor):
		return "below-floor"
	case errors.Is(err, cryptojob.ErrKeyNotFound):
		return "unknown-key"
	case errors.Is(err, cryptojob.ErrBadSignature), errors.Is(err, cryptojob.ErrWrongKey):
		return "signature"
	case strings.Contains(err.Error(), "refused"):
		return "body-or-clock"
	}
	return ""
}

type enrolKit struct {
	Cases []enrolCase `json:"cases"`
}

type enrolCase struct {
	Name       string             `json:"name"`
	Want       string             `json:"want"`
	Reason     string             `json:"reason"`
	SecretText string             `json:"secret_text"`
	Request    egret.EnrolRequest `json:"request"`
	ProofInput string             `json:"proof_input"`
}

// @obligation AC-75
// TestAC75GoVerifiesTheEnrolVectors runs the shared enrolment vectors through the Go egret package: the pass vector's
// proof is remade byte for byte over the pinned input and verifies, a suite changed in transit or a wrong secret is
// refused on the proof, and a missing suite or one below the floor is refused as below the floor.
func TestAC75GoVerifiesTheEnrolVectors(t *testing.T) {
	var kit enrolKit
	conformance(t, filepath.Join("signing", "enrol"), &kit)
	expect(t, len(kit.Cases) > 0, "no enrolment vectors")
	for _, c := range kit.Cases {
		secret := []byte(c.SecretText)
		_, err := egret.VerifyEnrolProof(secret, c.Request)
		switch {
		case c.Want == "pass":
			passEnrol(t, c, secret, err)
		case c.Reason == "below-floor":
			is(t, err, cryptojob.ErrBelowFloor, c.Name)
			is(t, err, egret.ErrRefused, c.Name)
			_, agreeErr := c.Request.Agree()
			is(t, agreeErr, cryptojob.ErrBelowFloor, c.Name+" through Agree")
		default:
			is(t, err, egret.ErrRefused, c.Name)
			expect(t, !errors.Is(err, cryptojob.ErrBelowFloor), "%s: got %v, want the proof refused", c.Name, err)
		}
	}
}

func passEnrol(t *testing.T, c enrolCase, secret []byte, err error) {
	t.Helper()
	noErr(t, err)
	der, _ := base64.StdEncoding.DecodeString(c.Request.PublicKey)
	input := base64.StdEncoding.EncodeToString(append(append(der, '\n'), c.Request.Suite...))
	proof, err := egret.EnrolProof(secret, der, c.Request.Suite)
	noErr(t, err)
	expect(t, proof == c.Request.Proof, "%s: the proof is not remade byte for byte", c.Name)
	expect(t, input == c.ProofInput, "%s: the proof input is not the pinned one", c.Name)
	noErr(t, c.Request.Valid())
}
