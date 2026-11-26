package passkey

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// The files of the server passkeys under the connector's state folder: passkeys/<person>.json is the one credential
// of a policy person, written once; passkeys/<person>.counter is its last sign counter; passkeys/codes/<sha256 of the
// code>.json is one enrol code waiting to be used.
const (
	folder      = "passkeys"
	codesFolder = "codes"
	folderMode  = 0o700
	fileMode    = 0o600
)

// CodeLife is how long an enrol code may be used: 10 minutes from when the server command printed it.
const CodeLife = 10 * time.Minute

// personPattern is a Baori person id, a ULID, the only name a credential file may have.
var personPattern = regexp.MustCompile(`^[0-7][0-9A-HJKMNP-TV-Z]{25}$`)

// ErrRegistered is the answer to enrolling a second passkey for a person who has one on this server.
var ErrRegistered = errors.New("passkey: this person already has a passkey on this server")

// credential is the record of one server passkey: the person it belongs to, its credential id and its public key.
type credential struct {
	Person       string    `json:"person"`
	CredentialID string    `json:"credential_id"`
	PublicKey    string    `json:"public_key"`
	AddedAt      time.Time `json:"added_at"`
}

// code is one enrol code waiting to be used: the person it enrols and when it stops working.
type code struct {
	Person    string    `json:"person"`
	ExpiresAt time.Time `json:"expires_at"`
}

// store is the passkey folder of one connector.
type store struct {
	dir string
}

func (s store) path(parts ...string) string {
	return filepath.Join(append([]string{s.dir, folder}, parts...)...)
}

// ensure makes the passkey folders, readable by the connector's user alone.
func (s store) ensure() error {
	if err := os.MkdirAll(s.path(codesFolder), folderMode); err != nil {
		return fmt.Errorf("making the passkey folder writable by the connector: %w", err)
	}
	return nil
}

// normal is a person id in its canonical uppercase form, and false for anything that is not a person id.
func normal(person string) (string, bool) {
	upper := strings.ToUpper(person)
	return upper, personPattern.MatchString(upper)
}

// IssueCode makes a single-use enrol code for a person, good for CodeLife from now, and keeps only its sha256 on the
// state volume. The server command baori-connector passkey:code prints the code it gives.
func IssueCode(dir, person string, now time.Time) (string, error) {
	upper, ok := normal(person)
	if !ok {
		return "", fmt.Errorf("%q is not a Baori person id; copy the person id from the trust policy", person)
	}
	s := store{dir: dir}
	if err := s.ensure(); err != nil {
		return "", err
	}
	raw := make([]byte, 10)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("making an enrol code: %w", err)
	}
	text := strings.ToUpper(hex.EncodeToString(raw))
	text = text[:5] + "-" + text[5:10] + "-" + text[10:15] + "-" + text[15:]
	record, err := json.Marshal(code{Person: upper, ExpiresAt: now.Add(CodeLife)})
	if err != nil {
		return "", fmt.Errorf("encoding the enrol code: %w", err)
	}
	if err := chain.WriteOnce(s.path(codesFolder, codeName(text)), record); err != nil {
		return "", fmt.Errorf("keeping the enrol code: %w", err)
	}
	return text, nil
}

// codeName is the file name of a code: the hex sha256 of its normal form, so the code itself is never on disk.
func codeName(text string) string {
	sum := sha256.Sum256([]byte(strings.ToUpper(strings.TrimSpace(text))))
	return hex.EncodeToString(sum[:]) + ".json"
}

// peekCode gives the person a code enrols while it is unused and younger than CodeLife, without using it.
func (s store) peekCode(text string, now time.Time) (string, error) {
	raw, err := os.ReadFile(s.path(codesFolder, codeName(text))) //nolint:gosec // the name is a hex sha256
	if err != nil {
		return "", chain.Refuse(chain.CodePasskeyEnrolCode)
	}
	var record code
	if json.Unmarshal(raw, &record) != nil || !now.Before(record.ExpiresAt) {
		_ = os.Remove(s.path(codesFolder, codeName(text))) //nolint:gosec // the name is a hex sha256
		return "", chain.Refuse(chain.CodePasskeyEnrolCode)
	}
	return record.Person, nil
}

// takeCode uses a code: removing its file succeeds once, so a second use of the same code is refused.
func (s store) takeCode(text string) error {
	if err := os.Remove(s.path(codesFolder, codeName(text))); err != nil { //nolint:gosec // the name is a hex sha256
		return chain.Refuse(chain.CodePasskeyEnrolCode)
	}
	return nil
}

// add writes the one credential of a person, once. A person who has one keeps it: ErrRegistered.
func (s store) add(person string, credentialID []byte, key *ecdsa.PublicKey, now time.Time) error {
	der, err := x509.MarshalPKIXPublicKey(key)
	if err != nil {
		return fmt.Errorf("encoding the passkey: %w", err)
	}
	raw, err := json.Marshal(credential{
		Person: person, CredentialID: base64.RawURLEncoding.EncodeToString(credentialID),
		PublicKey: base64.StdEncoding.EncodeToString(der), AddedAt: now.UTC(),
	})
	if err != nil {
		return fmt.Errorf("encoding the passkey: %w", err)
	}
	err = chain.WriteOnce(s.path(person+".json"), raw)
	if errors.Is(err, fs.ErrExist) {
		return ErrRegistered
	}
	return err
}

// has reports whether a person has a passkey on this server.
func (s store) has(person string) bool {
	_, err := os.Stat(s.path(person + ".json"))
	return err == nil
}

// find gives the person and key of a credential id, and false when no person on this server registered it.
func (s store) find(credentialID []byte) (string, *ecdsa.PublicKey, bool) {
	entries, err := os.ReadDir(s.path())
	if err != nil {
		return "", nil, false
	}
	want := base64.RawURLEncoding.EncodeToString(credentialID)
	for _, entry := range entries {
		person, isRecord := strings.CutSuffix(entry.Name(), ".json")
		if !isRecord || !personPattern.MatchString(person) {
			continue
		}
		raw, err := os.ReadFile(s.path(entry.Name()))
		var record credential
		if err != nil || json.Unmarshal(raw, &record) != nil ||
			subtle.ConstantTimeCompare([]byte(record.CredentialID), []byte(want)) != 1 {
			continue
		}
		if key, ok := publicKey(record.PublicKey); ok && record.Person == person {
			return person, key, true
		}
	}
	return "", nil, false
}

func publicKey(text string) (*ecdsa.PublicKey, bool) {
	der, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		return nil, false
	}
	parsed, err := x509.ParsePKIXPublicKey(der)
	key, ok := parsed.(*ecdsa.PublicKey)
	return key, err == nil && ok
}

// counter is the last sign counter of a person's passkey, 0 before the first assertion.
func (s store) counter(person string) (uint32, error) {
	raw, err := os.ReadFile(s.path(person + ".counter"))
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("reading the passkey counter: %w", err)
	}
	value, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 32)
	if err != nil {
		return 0, fmt.Errorf("reading the passkey counter: %w", err)
	}
	return uint32(value), nil
}

// setCounter replaces the counter of a person's passkey: a temporary file, synced, then renamed over the old one.
func (s store) setCounter(person string, value uint32) error {
	temp, err := os.CreateTemp(s.path(), ".counter-*")
	if err != nil {
		return fmt.Errorf("writing the passkey counter: %w", err)
	}
	defer func() { _ = os.Remove(temp.Name()) }()
	_, written := temp.WriteString(strconv.FormatUint(uint64(value), 10))
	if err := errors.Join(written, temp.Sync(), temp.Close()); err != nil {
		return fmt.Errorf("writing the passkey counter: %w", err)
	}
	if err := os.Rename(temp.Name(), s.path(person+".counter")); err != nil {
		return fmt.Errorf("writing the passkey counter: %w", err)
	}
	return nil
}
