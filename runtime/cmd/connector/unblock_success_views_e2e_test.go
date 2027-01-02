package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/passkey"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
	"github.com/baori-ai/baori/runtime/internal/egret/serverid"
	"github.com/baori-ai/baori/runtime/internal/egret/viewlink"
)

// enrolWired registers a wired passkey for the person through the served enrol page, with a code issued on the
// server's folder as the passkey:code command issues it.
func enrolWired(t *testing.T, r *unblockRig, person string) *wiredPasskey {
	t.Helper()
	code, err := passkey.IssueCode(r.dir, person, testNow())
	if err != nil {
		t.Fatal(err)
	}
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	p := &wiredPasskey{key: key, id: make([]byte, 16)}
	_, _ = rand.Read(p.id)
	challenge := p.enrolChallenge(t, r, code)
	object := wiredHead(wiredMapMajor, 3)
	object = append(object, wiredItem(wiredTextMajor, []byte("fmt"))...)
	object = append(object, wiredItem(wiredTextMajor, []byte("none"))...)
	object = append(object, wiredItem(wiredTextMajor, []byte("attStmt"))...)
	object = append(object, wiredHead(wiredMapMajor, 0)...)
	object = append(object, wiredItem(wiredTextMajor, []byte("authData"))...)
	object = append(object, wiredItem(wiredByteMajor, p.authData(true))...)
	form := url.Values{
		"challenge_id": {challenge.id}, "code": {code}, "credential_id": {raw64(p.id)},
		"client_data_json":   {raw64(wiredClientData("webauthn.create", challenge.bytes))},
		"attestation_object": {raw64(object)},
	}
	enrolled := r.call(t, http.MethodPost, "/_baori/v1/passkeys/new", "application/x-www-form-urlencoded",
		[]byte(form.Encode()))
	if enrolled.status != http.StatusCreated {
		t.Fatalf("the passkey enrol answered %d: %s", enrolled.status, enrolled.body)
	}
	return p
}

// wiredChallenge is a challenge the server made: its id and its bytes.
type wiredChallenge struct {
	id    string
	bytes []byte
}

// challenge asks the served challenge route for a challenge for a purpose bound to a value.
func (p *wiredPasskey) challenge(t *testing.T, r *unblockRig, purpose seams.Purpose, binding string) wiredChallenge {
	t.Helper()
	return p.asked(t, r, map[string]string{"purpose": string(purpose), "binding": binding})
}

// enrolChallenge asks the served challenge route for an enrol challenge with an enrol code.
func (p *wiredPasskey) enrolChallenge(t *testing.T, r *unblockRig, code string) wiredChallenge {
	t.Helper()
	return p.asked(t, r, map[string]string{
		"purpose": string(passkey.PurposeEnrol), "binding": "", passkey.FieldCode: code,
	})
}

// asked posts a challenge ask and decodes the challenge it answers.
func (p *wiredPasskey) asked(t *testing.T, r *unblockRig, body map[string]string) wiredChallenge {
	t.Helper()
	ask, _ := json.Marshal(body)
	got := r.call(t, http.MethodPost, "/_baori/v1/passkeys/challenge", "application/json", ask)
	var answer struct {
		ID        string `json:"id"`
		Challenge string `json:"challenge"`
	}
	if got.status != http.StatusOK || json.Unmarshal([]byte(got.body), &answer) != nil {
		t.Fatalf("the challenge answered %d %s", got.status, got.body)
	}
	raw, err := base64.RawURLEncoding.DecodeString(answer.Challenge)
	if err != nil {
		t.Fatal(err)
	}
	return wiredChallenge{id: answer.ID, bytes: raw}
}

// assertion answers a fresh view challenge bound to the nonce, as the viewing link page's body.
func (p *wiredPasskey) assertion(t *testing.T, r *unblockRig, nonce string) []byte {
	t.Helper()
	c := p.challenge(t, r, seams.PurposeView, nonce)
	p.counter++
	data := p.authData(false)
	client := wiredClientData("webauthn.get", c.bytes)
	sum := sha256.Sum256(client)
	digest := sha256.Sum256(append(append([]byte{}, data...), sum[:]...))
	signature, err := ecdsa.SignASN1(rand.Reader, p.key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{
		"challenge_id": c.id, "credential_id": raw64(p.id), "client_data_json": raw64(client),
		"authenticator_data": raw64(data), "signature": raw64(signature),
	})
	return body
}

// authData is the authenticatorData for the rig's relying party, with the credential and its COSE key when
// registering.
func (p *wiredPasskey) authData(withKey bool) []byte {
	host, _ := url.Parse(serverOrigin)
	rp := sha256.Sum256([]byte(host.Hostname()))
	out := append([]byte{}, rp[:]...)
	flags := byte(wiredUPUV)
	if withKey {
		flags |= wiredAT
	}
	out = append(out, flags)
	out = binary.BigEndian.AppendUint32(out, p.counter)
	if !withKey {
		return out
	}
	out = append(out, make([]byte, 16)...)
	out = binary.BigEndian.AppendUint16(out, uint16(len(p.id)&0xffff))
	out = append(out, p.id...)
	point, _ := p.key.PublicKey.Bytes()
	cose := wiredHead(wiredMapMajor, 5)
	for _, pair := range [][2]int{{1, 2}, {3, -7}, {-1, 1}} {
		cose = append(cose, wiredInt(pair[0])...)
		cose = append(cose, wiredInt(pair[1])...)
	}
	cose = append(cose, wiredInt(-2)...)
	cose = append(cose, wiredItem(wiredByteMajor, point[1:33])...)
	cose = append(cose, wiredInt(-3)...)
	cose = append(cose, wiredItem(wiredByteMajor, point[33:])...)
	return append(out, cose...)
}

func wiredClientData(kind string, challenge []byte) []byte {
	raw, _ := json.Marshal(map[string]string{"type": kind, "challenge": raw64(challenge), "origin": serverOrigin})
	return raw
}

// wiredHead is a CBOR head with a one-byte argument for anything past 23.
func wiredHead(major byte, value int) []byte {
	if value < 24 {
		return []byte{major<<5 | byte(value&0x1f)}
	}
	return []byte{major<<5 | 24, byte(value & 0xff)}
}

func wiredInt(value int) []byte {
	if value < 0 {
		return wiredHead(1, -1-value)
	}
	return wiredHead(0, value)
}

func wiredItem(major byte, value []byte) []byte {
	return append(wiredHead(major, len(value)), value...)
}

func raw64(raw []byte) string { return base64.RawURLEncoding.EncodeToString(raw) }

// viewLinkFor is a viewing link for personOne in staging for a purpose, addressed to this server's reported name and
// the policy's project, signed by the pinned Egret statement key, with its own nonce.
func (r *unblockRig) viewLinkFor(t *testing.T, purpose, nonce string) string {
	t.Helper()
	now := testNow()
	raw, _ := json.Marshal(contract.ViewLink{
		Nonce: nonce, Person: personOne, Environment: stagingEnv, Purpose: purpose,
		Audience:  contract.ViewLinkAudience{Project: contract.ProjectId(r.project), Server: serverid.Name(envFrom(r.env))},
		IssuedAt:  contract.UtcTime(now.Format(time.RFC3339)),
		ExpiresAt: contract.UtcTime(now.Add(viewlink.MaxLife).Format(time.RFC3339)),
	})
	signer, err := dsse.NewSigner(statementKid, dsse.SchemeECDSAP256SHA256, r.document)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := signer.Sign(dsse.PayloadTypeC9ViewLink, raw)
	if err != nil {
		t.Fatal(err)
	}
	return raw64(envelope)
}

// @obligation AC-90
// TestAC90ASignedCompareAndSamplesLinkOpensThroughTheServedPagesWithAPasskey proves the comparison and samples pages
// answer on the served public address end to end: a person of the policy registers a passkey through the enrol page,
// a compare link and a samples link Egret signed for this server's reported name each open with that passkey and
// answer their purpose for staging, and a link opened again is refused view-link-used.
func TestAC90ASignedCompareAndSamplesLinkOpensThroughTheServedPagesWithAPasskey(t *testing.T) {
	r := newUnblockRig(t, nil)
	key := enrolWired(t, r, personOne)
	base := "http://" + r.public
	for i, purpose := range []string{viewlink.PurposeCompare, viewlink.PurposeSamples} {
		nonce := "nonce-" + strings.Repeat("v", 20) + purpose
		path := "/_baori/v1/" + purpose
		headers := map[string]string{
			typeHeader: "application/json", chain.ViewLinkHeader: r.viewLinkFor(t, purpose, nonce),
		}
		opened := sendTo(t, base, http.MethodPost, path, headers, key.assertion(t, r, nonce))
		var answer struct {
			Purpose     string `json:"purpose"`
			Environment string `json:"environment"`
			State       string `json:"state"`
		}
		if opened.status != http.StatusOK || json.Unmarshal([]byte(opened.body), &answer) != nil ||
			answer.Purpose != purpose || answer.Environment != stagingEnv || answer.State == "" {
			t.Fatalf("link %d for %s answered %d %s", i, purpose, opened.status, opened.body)
		}
		again := sendTo(t, base, http.MethodPost, path, headers, key.assertion(t, r, nonce))
		if again.code != chain.CodeViewLinkUsed {
			t.Fatalf("the %s link opened again answered %d %s", purpose, again.status, again.body)
		}
	}
}
