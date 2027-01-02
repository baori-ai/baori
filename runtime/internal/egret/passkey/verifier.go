// Package passkey is the server's own passkey (FR-34), on the standard library only: WebAuthn ES256 credentials on
// P-256 with attestation "none", one per policy person per server, kept write-once in the connector's state folder and
// added with a single-use 10-minute enrol code. Verifier implements seams.PasskeyVerifier: every challenge is made by
// the server, used once and good for two minutes, and an assertion is accepted only on this server's exact origin and
// rpId, with user presence and user verification, a sign counter above the last and a credential of a person in the
// current trust policy.
package passkey

import (
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// ChallengeLife is how long a challenge may be answered.
const ChallengeLife = 2 * time.Minute

// PurposeEnrol is the purpose of the challenge a new passkey is registered with.
const PurposeEnrol seams.Purpose = "enrol"

// maxOpen is the most challenges the server keeps open at once; past it the oldest is dropped.
const maxOpen = 1024

// ErrNotInPolicy marks a refusal of a credential whose person is not in the current trust policy, so a page can say
// so with its own code.
var ErrNotInPolicy = errors.New("passkey: the person of this passkey is not in the current trust policy")

// Persons gives the person ids of the current trust policy (keys[].person).
type Persons func(ctx context.Context) ([]string, error)

// Options are what the verifier is bound to: the connector's state folder, its public origin
// (BAORI_CONNECTOR_ORIGIN), the people of the current policy, the clock and the logger of the audit lines.
type Options struct {
	Dir     string
	Origin  string
	Persons Persons
	Now     seams.Now
	Log     *slog.Logger
}

// Verifier is the server passkey verifier (seams.PasskeyVerifier).
type Verifier struct {
	opts  Options
	rpID  string
	store store
	mu    sync.Mutex
	open  map[string]seams.Challenge
	spent map[string]time.Time
}

var _ seams.PasskeyVerifier = (*Verifier)(nil)

// New checks the options and makes the passkey folders. The origin must be an https origin with no path, or http on
// localhost for a local try; its host is the rpId.
func New(opts Options) (*Verifier, error) {
	if opts.Dir == "" || opts.Persons == nil || opts.Now == nil {
		return nil, errors.New("the server passkey needs the connector folder, the people of the policy and a " +
			"clock; bind each in the connector wiring")
	}
	rpID, err := rpIDOf(opts.Origin)
	if err != nil {
		return nil, err
	}
	if opts.Log == nil {
		opts.Log = slog.Default()
	}
	v := &Verifier{
		opts: opts, rpID: rpID, store: store{dir: opts.Dir},
		open: map[string]seams.Challenge{}, spent: map[string]time.Time{},
	}
	if err := v.store.ensure(); err != nil {
		return nil, err
	}
	return v, nil
}

// rpIDOf is the host of a plain origin: https with a host and nothing else, or http on localhost.
func rpIDOf(text string) (string, error) {
	origin, err := url.Parse(text)
	if err == nil {
		local := origin.Scheme == "http" && origin.Hostname() == "localhost"
		plain := origin.Host != "" && text == origin.Scheme+"://"+origin.Host
		if (origin.Scheme == "https" || local) && plain {
			return origin.Hostname(), nil
		}
	}
	return "", fmt.Errorf("BAORI_CONNECTOR_ORIGIN is %q; set it to this server's https origin, such as "+
		"https://runtime.example.com, with no path", text)
}

// RPID is the relying party id of this server: the host of its public origin.
func (v *Verifier) RPID() string {
	return v.rpID
}

// Challenge makes a challenge of 32 random bytes for a purpose and a binding, good for ChallengeLife.
func (v *Verifier) Challenge(_ context.Context, purpose seams.Purpose, binding string) (seams.Challenge, error) {
	raw := make([]byte, 48)
	if _, err := rand.Read(raw); err != nil {
		return seams.Challenge{}, fmt.Errorf("making a passkey challenge: %w", err)
	}
	now := v.opts.Now()
	c := seams.Challenge{
		ID: hex.EncodeToString(raw[32:]), Bytes: raw[:32], Purpose: purpose, Binding: binding, RPID: v.rpID,
		ExpiresAt: now.Add(ChallengeLife),
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.sweep(now)
	if len(v.open) >= maxOpen {
		oldest := ""
		for id, one := range v.open {
			if oldest == "" || one.ExpiresAt.Before(v.open[oldest].ExpiresAt) {
				oldest = id
			}
		}
		delete(v.open, oldest)
	}
	v.open[c.ID] = c
	return c, nil
}

// sweep forgets the challenges and spent ids past their life.
func (v *Verifier) sweep(now time.Time) {
	for id, c := range v.open {
		if now.After(c.ExpiresAt) {
			delete(v.open, id)
		}
	}
	for id, until := range v.spent {
		if now.After(until) {
			delete(v.spent, id)
		}
	}
}

// take spends a challenge: a spent one is passkey-challenge-spent, an unknown one passkey-refused, and one of another
// purpose or binding, or past its life, passkey-refused. It is spent whatever the answer.
func (v *Verifier) take(id string, purpose seams.Purpose, binding string) (seams.Challenge, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, spent := v.spent[id]; spent {
		return seams.Challenge{}, chain.Refuse(chain.CodePasskeyChallengeSpent)
	}
	c, ok := v.open[id]
	if !ok {
		return seams.Challenge{}, chain.Refuse(chain.CodePasskeyRefused)
	}
	delete(v.open, id)
	v.spent[id] = c.ExpiresAt
	if c.Purpose != purpose || c.Binding != binding || v.opts.Now().After(c.ExpiresAt) {
		return seams.Challenge{}, chain.Refuse(chain.CodePasskeyRefused)
	}
	return c, nil
}

// Verify spends the challenge an assertion answers and gives the policy person its credential belongs to. It writes
// one audit line with the person id, the time and the result.
func (v *Verifier) Verify(ctx context.Context, purpose seams.Purpose, binding string, a seams.Assertion) (string,
	error,
) {
	person, err := v.verify(ctx, purpose, binding, a)
	v.audit("passkey assertion", purpose, person, err)
	return person, err
}

func (v *Verifier) verify(ctx context.Context, purpose seams.Purpose, binding string, a seams.Assertion) (string,
	error,
) {
	c, err := v.take(a.ChallengeID, purpose, binding)
	if err != nil {
		return "", err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	person, key, ok := v.store.find(a.CredentialID)
	if !ok {
		return "", chain.Refuse(chain.CodePasskeyNotRegistered)
	}
	if err := v.inPolicy(ctx, person); err != nil {
		return person, err
	}
	data, err := v.asserted(c, key, a)
	if err != nil {
		return person, err
	}
	return person, v.rise(person, data.counter)
}

// asserted checks an assertion answers the challenge on this server, with the user present and verified, signed by
// the credential's key.
func (v *Verifier) asserted(c seams.Challenge, key *ecdsa.PublicKey, a seams.Assertion) (authData, error) {
	if err := v.clientData(a.ClientDataJSON, "webauthn.get", c.Bytes); err != nil {
		return authData{}, err
	}
	data, err := readAuthData(a.AuthenticatorData, false)
	if err != nil || !v.present(data) || !signed(key, a) {
		return authData{}, chain.Refuse(chain.CodePasskeyRefused)
	}
	return data, nil
}

// rise records a sign counter strictly above the last one of the person's passkey, and refuses any other. A stored
// and a received counter both 0 is an authenticator that does not count, such as a synced platform passkey (WebAuthn
// section 6.1.1), and is accepted; once either is above 0 the counter must rise.
func (v *Verifier) rise(person string, counter uint32) error {
	last, err := v.store.counter(person)
	if err != nil {
		return err
	}
	if counter == 0 && last == 0 {
		return nil
	}
	if counter <= last {
		return chain.Refuse(chain.CodePasskeyRefused)
	}
	return v.store.setCounter(person, counter)
}

// inPolicy refuses a person the current trust policy does not list, with passkey-refused and ErrNotInPolicy: removing
// a person from the policy removes their reach and keeps their record.
func (v *Verifier) inPolicy(ctx context.Context, person string) error {
	persons, err := v.opts.Persons(ctx)
	if err != nil {
		return fmt.Errorf("reading the people of the trust policy: %w", err)
	}
	if !slices.ContainsFunc(persons, func(one string) bool { return strings.EqualFold(one, person) }) {
		return errors.Join(chain.Refuse(chain.CodePasskeyRefused), ErrNotInPolicy)
	}
	return nil
}

// clientData checks clientDataJSON: its type, the challenge it answers and this server's exact origin. A
// cross-origin answer is refused.
func (v *Verifier) clientData(raw []byte, kind string, challenge []byte) error {
	var data struct {
		Type        string `json:"type"`
		Challenge   string `json:"challenge"`
		Origin      string `json:"origin"`
		CrossOrigin bool   `json:"crossOrigin"`
	}
	if json.Unmarshal(raw, &data) != nil {
		return chain.Refuse(chain.CodePasskeyRefused)
	}
	answered, err := base64.RawURLEncoding.DecodeString(data.Challenge)
	if err != nil || data.Type != kind || data.Origin != v.opts.Origin || data.CrossOrigin ||
		subtle.ConstantTimeCompare(answered, challenge) != 1 {
		return chain.Refuse(chain.CodePasskeyRefused)
	}
	return nil
}

// present checks the rpIdHash is the sha256 of this server's host and that the user was present and verified.
func (v *Verifier) present(data authData) bool {
	want := sha256.Sum256([]byte(v.rpID))
	return subtle.ConstantTimeCompare(data.rpIDHash[:], want[:]) == 1 &&
		data.flags&flagUP != 0 && data.flags&flagUV != 0
}

// signed checks the ES256 signature over authenticatorData and the sha256 of clientDataJSON.
func signed(key *ecdsa.PublicKey, a seams.Assertion) bool {
	sum := sha256.Sum256(a.ClientDataJSON)
	message := append(append([]byte{}, a.AuthenticatorData...), sum[:]...)
	digest := sha256.Sum256(message)
	return ecdsa.VerifyASN1(key, digest[:], a.Signature)
}

// Registration is a new passkey sent from the enrol page: the challenge it answers, its credential id, clientDataJSON
// and the attestation object.
type Registration struct {
	ChallengeID       string
	CredentialID      []byte
	ClientDataJSON    []byte
	AttestationObject []byte
}

// Enrol registers the passkey of the person an unused enrol code names, once: the code must be unused and younger
// than 10 minutes (passkey-enrol-code), the person in the current policy, and the registration an ES256 credential
// with attestation "none" made on this server with the user present and verified (passkey-refused). The code is used
// only once everything passed. It writes one audit line.
func (v *Verifier) Enrol(ctx context.Context, enrolCode string, r Registration) (string, error) {
	person, err := v.enrol(ctx, enrolCode, r)
	v.audit("passkey enrol", PurposeEnrol, person, err)
	return person, err
}

func (v *Verifier) enrol(ctx context.Context, enrolCode string, r Registration) (string, error) {
	person, err := v.store.peekCode(enrolCode, v.opts.Now())
	if err != nil {
		return "", err
	}
	c, err := v.take(r.ChallengeID, PurposeEnrol, "")
	if err != nil {
		return person, err
	}
	if err := v.inPolicy(ctx, person); err != nil {
		return person, err
	}
	data, err := v.registered(c, r)
	if err != nil {
		return person, err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, _, taken := v.store.find(data.credentialID); taken || v.store.has(person) {
		return person, ErrRegistered
	}
	if err := v.store.takeCode(enrolCode); err != nil {
		return person, err
	}
	if err := v.store.add(person, data.credentialID, data.key, v.opts.Now()); err != nil {
		return person, err
	}
	return person, v.store.setCounter(person, data.counter)
}

// registered checks a registration answers the enrol challenge on this server with attestation "none", the user
// present and verified, and an ES256 credential whose id is the one sent.
func (v *Verifier) registered(c seams.Challenge, r Registration) (authData, error) {
	if err := v.clientData(r.ClientDataJSON, "webauthn.create", c.Bytes); err != nil {
		return authData{}, err
	}
	raw, err := attestationNone(r.AttestationObject)
	if err != nil {
		return authData{}, chain.Refuse(chain.CodePasskeyRefused)
	}
	data, err := readAuthData(raw, true)
	if err != nil || !v.present(data) || subtle.ConstantTimeCompare(data.credentialID, r.CredentialID) != 1 {
		return authData{}, chain.Refuse(chain.CodePasskeyRefused)
	}
	return data, nil
}

// audit writes one line per passkey check: what it was, the purpose, the person id when known, the time and the
// result code. It never writes a credential, a challenge or a code.
func (v *Verifier) audit(event string, purpose seams.Purpose, person string, err error) {
	result := "accepted"
	switch {
	case errors.Is(err, ErrRegistered):
		result = codeRegistered
	case err != nil:
		result = codeOf(err)
	}
	v.opts.Log.Info(event, "purpose", string(purpose), "person", person, "at", v.opts.Now().UTC(),
		"result", result)
}
