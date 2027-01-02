//go:build dockerproofs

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
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/gate"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// chainProject is the project of the test policies, which the release gate is made for.
const chainProject = "P-01M8A2B3C4D5E6F7G8H9J0K1M2"

// targetPlatform is the platform of the agent image every release targets.
const targetPlatform = "linux/amd64"

// fieldSequence is the sequence field of a release document.
const fieldSequence = "sequence"

// releaseSpec is one release the proofs sign: its sequence, the policy it names and its image target.
type releaseSpec struct {
	sequence int64
	policy   string
	image    string
	// previous is the digest of the release this one continues; empty for the first.
	previous string
}

// releaseOf is the exact bytes of a release.json of the project of the test policies with an empty projection and
// the agent image as its one target.
func releaseOf(t *testing.T, r releaseSpec) []byte {
	t.Helper()
	registry, repository, _ := strings.Cut(agentRepository(), "/")
	var previous any
	if r.previous != "" {
		previous = r.previous
	}
	raw, err := json.Marshal(map[string]any{
		"schema_version": "1.1.0", "doc_type": "baori.release", "release_id": "R-01M8A4ZK3V9Q7W2X5Y6B8C1D0E",
		fieldSequence: r.sequence, "previous": previous, "created_at": time.Now().UTC().Format(time.RFC3339),
		"project":      map[string]any{"id": chainProject, "name": "refund-helper"},
		"source":       map[string]any{"commit": "54f0a084805c20daeb19c7e25dc0f87b714faae2", "dirty": false},
		"trust_policy": r.policy, "projection": map[string]any{"agents": []any{}},
		"targets": []any{map[string]any{"platform": targetPlatform, "image": map[string]any{
			"registry": registry, "repository": repository, "digest": r.image,
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// approvalOf is the bundle of a production approval statement at sequence for the releases, signed by a strict
// presence key of the policy, as the laptop's Touch ID co-signature makes it.
func approvalOf(t *testing.T, signer signingKey, sequence int64, policy string, releases ...[]byte) []byte {
	t.Helper()
	digests := make([]contract.Digest, 0, len(releases))
	for _, release := range releases {
		digests = append(digests, contract.Digest(chain.DigestOf(release)))
	}
	raw, err := json.Marshal(contract.ApprovalStatement{
		SchemaVersion: "1.0.0", DocType: "baori.approval-statement", Application: chainProject,
		Environment: gate.Production, Sequence: sequence, PolicyDigest: contract.Digest(policy), Releases: digests,
		IssuedAt: contract.UtcTime(time.Now().UTC().Format(time.RFC3339)),
	})
	if err != nil {
		t.Fatal(err)
	}
	return bundleOf(dsse.PayloadTypeApprovalStatement, raw, signer)
}

// agentRepository is where the proof pushes its agent image: the image registry of the Docker proofs.
func agentRepository() string {
	return strings.TrimSuffix(os.Getenv("BAORI_TEST_IMAGE_REGISTRY"), "/") + "/baori-chain-agent"
}

// agentImage builds the B26 layout of an agent with no plans, pushes it to the proofs' registry and gives its digest,
// which the engine then resolves locally by repository and digest as the layout reader names it.
func agentImage(t *testing.T) string {
	t.Helper()
	if os.Getenv("BAORI_TEST_IMAGE_REGISTRY") == "" {
		t.Fatal("the compose proofs push to the image registry of npm run test:dockerproofs; " +
			"set BAORI_TEST_IMAGE_REGISTRY to it")
	}
	dir := t.TempDir()
	files := map[string]string{
		"Dockerfile":        "FROM scratch\nCOPY task /var/task\nCMD [\"/var/task/agent\"]\n",
		"task/entries.json": "{}\n", "task/tools.json": "{}\n", "task/plans/.keep": "",
	}
	for name, body := range files {
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(name)), 0o755); err != nil { //nolint:gosec // a test build
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil { //nolint:gosec // a build input
			t.Fatal(err)
		}
	}
	tag := agentRepository() + ":proof"
	docker := func(args ...string) string {
		out, err := exec.CommandContext(t.Context(), "docker", args...).CombinedOutput() //nolint:gosec // the proof's
		if err != nil {
			t.Fatalf("docker %s: %v: %s", strings.Join(args, " "), err, out)
		}
		return string(out)
	}
	docker("build", "-q", "-t", tag, dir)
	docker("push", "-q", tag)
	pushed := docker("image", "inspect", "--format", "{{join .RepoDigests \"\\n\"}}", tag)
	for line := range strings.SplitSeq(strings.TrimSpace(pushed), "\n") {
		if repository, digest, ok := strings.Cut(line, "@"); ok && repository == agentRepository() {
			return digest
		}
	}
	t.Fatalf("the pushed agent image has no digest in %s: %q", agentRepository(), pushed)
	return ""
}

// softPasskey is a software ES256 authenticator, the person's server passkey in the test: it makes the registration
// and the assertions a browser passkey would, for the connector's origin.
type softPasskey struct {
	key     *ecdsa.PrivateKey
	id      []byte
	counter uint32
}

// The CBOR major types, COSE labels and authenticatorData flags the passkey writes (WebAuthn level 2).
const (
	cborUnsigned = 0
	cborNegative = 1
	cborBytes    = 2
	cborText     = 3
	cborMap      = 5
	flagsUPUV    = 0x01 | 0x04
	flagAT       = 0x40
)

// enrolCode matches the code the server command prints: four groups of hex.
var enrolCode = regexp.MustCompile(`[0-9A-F]{5}-[0-9A-F]{5}-[0-9A-F]{5}-[0-9A-F]{5}`)

// enrolPasskey registers a new software passkey for a person: the server command passkey:code prints the 10-minute
// code inside the connector container, and the enrol page takes the registration with attestation "none".
func enrolPasskey(t *testing.T, p *proof, person string) *softPasskey {
	t.Helper()
	out, err := p.output("docker", "compose", "-p", project, "-f", "docker/compose.yaml", "--profile", "connector",
		"exec", "-T", "connector", "/connector", commandPasskey, "--person", person)
	code := enrolCode.FindString(out)
	if err != nil || code == "" {
		t.Fatalf("passkey:code printed no code: %v: %s", err, out)
	}
	return enrolWith(t, code)
}

// enrolWith registers a new software passkey with an enrol code through the enrol page.
func enrolWith(t *testing.T, code string) *softPasskey {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	s := &softPasskey{key: key, id: make([]byte, 16)}
	_, _ = rand.Read(s.id)
	challenge := s.asked(t, map[string]string{"purpose": "enrol", "binding": "", "code": code})
	object := cborHead(cborMap, 3)
	object = append(object, cborItem(cborText, []byte("fmt"))...)
	object = append(object, cborItem(cborText, []byte("none"))...)
	object = append(object, cborItem(cborText, []byte("attStmt"))...)
	object = append(object, cborHead(cborMap, 0)...)
	object = append(object, cborItem(cborText, []byte("authData"))...)
	object = append(object, cborItem(cborBytes, s.authData(true))...)
	form := url.Values{
		"challenge_id": {challenge.ID}, "code": {code}, "credential_id": {b64(s.id)},
		"client_data_json": {b64(clientData("webauthn.create", challenge.bytes))}, "attestation_object": {b64(object)},
	}
	enrolled := roadCall(t, http.MethodPost, "/_baori/v1/passkeys/new", "application/x-www-form-urlencoded",
		[]byte(form.Encode()))
	if enrolled.status != http.StatusCreated || !strings.Contains(enrolled.body, footer) {
		t.Fatalf("the passkey enrol answered %d: %s", enrolled.status, enrolled.body)
	}
	return s
}

// asked is a challenge the server made: its id and its bytes.
type asked struct {
	ID    string
	bytes []byte
}

// challenge asks the server for a challenge for a purpose bound to a digest.
func (s *softPasskey) challenge(t *testing.T, purpose seams.Purpose, binding string) asked {
	t.Helper()
	return s.asked(t, map[string]string{"purpose": string(purpose), "binding": binding})
}

// asked posts a challenge ask, an enrol one with its enrol code, and decodes the challenge it answers.
func (s *softPasskey) asked(t *testing.T, body map[string]string) asked {
	t.Helper()
	ask, _ := json.Marshal(body)
	got := roadCall(t, http.MethodPost, "/_baori/v1/passkeys/challenge", "application/json", ask)
	var answer struct {
		ID        string `json:"id"`
		Challenge string `json:"challenge"`
	}
	if got.status != http.StatusOK || json.Unmarshal([]byte(got.body), &answer) != nil {
		t.Fatalf("the challenge answered %+v", got)
	}
	raw, err := base64.RawURLEncoding.DecodeString(answer.Challenge)
	if err != nil {
		t.Fatalf("the challenge is not base64url: %v", err)
	}
	return asked{ID: answer.ID, bytes: raw}
}

// post answers a fresh challenge for the purpose and binding with an assertion and posts it with the form's fields.
func (s *softPasskey) post(t *testing.T, path string, purpose seams.Purpose, binding string, form url.Values) reply {
	t.Helper()
	c := s.challenge(t, purpose, binding)
	s.counter++
	data := s.authData(false)
	client := clientData("webauthn.get", c.bytes)
	sum := sha256.Sum256(client)
	digest := sha256.Sum256(append(append([]byte{}, data...), sum[:]...))
	signature, err := ecdsa.SignASN1(rand.Reader, s.key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	form.Set("challenge_id", c.ID)
	form.Set("credential_id", b64(s.id))
	form.Set("client_data_json", b64(client))
	form.Set("authenticator_data", b64(data))
	form.Set("signature", b64(signature))
	return roadCall(t, http.MethodPost, path, "application/x-www-form-urlencoded", []byte(form.Encode()))
}

// authData is the authenticatorData for the connector's relying party, with the credential and its COSE key when
// registering.
func (s *softPasskey) authData(withKey bool) []byte {
	host, _ := url.Parse(connectorOrigin)
	rp := sha256.Sum256([]byte(host.Hostname()))
	out := append([]byte{}, rp[:]...)
	flags := byte(flagsUPUV)
	if withKey {
		flags |= flagAT
	}
	out = append(out, flags)
	out = binary.BigEndian.AppendUint32(out, s.counter)
	if !withKey {
		return out
	}
	out = append(out, make([]byte, 16)...)
	out = binary.BigEndian.AppendUint16(out, uint16(len(s.id)&0xffff))
	out = append(out, s.id...)
	point, _ := s.key.PublicKey.Bytes()
	cose := cborHead(cborMap, 5)
	for _, pair := range [][2]int{{1, 2}, {3, -7}, {-1, 1}} {
		cose = append(cose, cborInt(pair[0])...)
		cose = append(cose, cborInt(pair[1])...)
	}
	cose = append(cose, cborInt(-2)...)
	cose = append(cose, cborItem(cborBytes, point[1:33])...)
	cose = append(cose, cborInt(-3)...)
	cose = append(cose, cborItem(cborBytes, point[33:])...)
	return append(out, cose...)
}

func clientData(kind string, challenge []byte) []byte {
	raw, _ := json.Marshal(map[string]string{
		"type": kind, "challenge": base64.RawURLEncoding.EncodeToString(challenge), "origin": connectorOrigin,
	})
	return raw
}

// cborHead is a CBOR head with a two-byte argument for anything past 23.
func cborHead(major byte, value int) []byte {
	if value < 24 {
		return []byte{major<<5 | byte(value&0x1f)}
	}
	return binary.BigEndian.AppendUint16([]byte{major<<5 | 25}, uint16(value&0xffff))
}

func cborInt(value int) []byte {
	if value < 0 {
		return cborHead(cborNegative, -1-value)
	}
	return cborHead(cborUnsigned, value)
}

func cborItem(major byte, value []byte) []byte {
	return append(cborHead(major, len(value)), value...)
}

func b64(raw []byte) string { return base64.RawURLEncoding.EncodeToString(raw) }
