package location

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// Production is the environment name that is production whatever the request says: a request cannot make it a
// staging environment by leaving its production flag false.
const Production = "production"

// rulesStrict is the trust-policy rule of an environment that takes strict keys only.
const rulesStrict = "strict"

// allowed checks a verified request against the trust policy of each environment the call covers (AF-D112): an
// environment the policy does not list, other than production, is signer-not-trusted; a strict environment needs a
// strict key among the signers, and a test environment any key of the policy; production needs a person, a strict
// presence key of the policy, else location-needs-person. It gives "" when every environment allows the call.
func allowed(by seams.SignedBy, environments []contract.LocationRequestLocationEnvironmentDef) string {
	for _, environment := range environments {
		if isProduction(environment) {
			if !signedWith(by, true) {
				return chain.CodeLocationNeedsPerson
			}
			continue
		}
		rules, listed := by.Policy.Environments[environment.Name]
		if !listed || len(by.KeyIDs) == 0 || (rules.Rules == rulesStrict && !signedWith(by, false)) {
			return chain.CodeSignerNotTrusted
		}
	}
	return ""
}

// isProduction reports whether an environment is production: flagged so, or named so.
func isProduction(environment contract.LocationRequestLocationEnvironmentDef) bool {
	return environment.Production || environment.Name == Production
}

// signedWith reports whether a strict key of the signing policy signed, and, when presence is asked, one that needs a
// present person to sign: a person's strict presence key, the gate's presenceKeys rule.
func signedWith(by seams.SignedBy, presence bool) bool {
	for _, key := range by.Policy.Keys {
		if !slices.Contains(by.KeyIDs, string(key.KeyID)) || !slices.Contains(key.Scope, chain.ScopeStrict) {
			continue
		}
		if key.Presence || !presence {
			return true
		}
	}
	return false
}

// Nonces is the replay guard of the location routes: a request is taken once per route target until it expires.
// It must hold its marks across restarts, as NonceFiles does.
type Nonces interface {
	// Take marks a key until a time, and reports false when a mark that has not run out already holds the key.
	Take(key string, until, now time.Time) (bool, error)
	// Release removes a mark, so the same request may finish a call the cloud failed.
	Release(key string) error
}

// replayKey is the replay mark of one call: the nonce and the place the call is for. A request that names staging and
// production is good once for the create call and once for each attach call.
func replayKey(doc contract.LocationRequest, environment string) string {
	sum := sha256.Sum256([]byte(doc.Nonce + "\x00" + doc.Location + "\x00" + environment))
	return hex.EncodeToString(sum[:])
}

// nonceFolder is the folder under the connector folder the replay marks are kept in, one file per mark.
const nonceFolder = "location-nonces"

// NonceFiles is the Nonces of the connector: each mark in <Dir>/location-nonces/<sha256 hex>, mode 0600, holding the
// time it runs out. The file names are digests, so no nonce is written in clear.
type NonceFiles struct {
	Dir string
	mu  sync.Mutex
}

// Take creates the mark's file once. A mark whose time ran out is replaced; marks that ran out are removed on the way.
func (n *NonceFiles) Take(key string, until, now time.Time) (bool, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	folder := filepath.Join(n.Dir, nonceFolder)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return false, fmt.Errorf("making the replay folder: %w", err)
	}
	n.prune(folder, now)
	path, err := markPath(folder, key)
	if err != nil {
		return false, err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // a digest-named file
	if errors.Is(err, os.ErrExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("writing a replay mark: %w", err)
	}
	_, writeErr := file.WriteString(until.UTC().Format(time.RFC3339Nano))
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return false, fmt.Errorf("writing a replay mark: %w", err)
	}
	return true, nil
}

// Release removes a mark; a mark already gone is fine.
func (n *NonceFiles) Release(key string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	path, err := markPath(filepath.Join(n.Dir, nonceFolder), key)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("removing a replay mark: %w", err)
	}
	return nil
}

// prune removes the marks whose time ran out; a mark that does not read is kept.
func (*NonceFiles) prune(folder string, now time.Time) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return
	}
	for _, entry := range entries {
		path := filepath.Join(folder, entry.Name())
		raw, err := os.ReadFile(path) //nolint:gosec // a file of the replay folder
		if err != nil {
			continue
		}
		until, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(string(raw)))
		if err == nil && now.After(until) {
			_ = os.Remove(path)
		}
	}
}

// markPath is the file of a mark; a key that is not 64 hex digits is never a file name.
func markPath(folder, key string) (string, error) {
	if len(key) != sha256.Size*2 || strings.Trim(key, "0123456789abcdef") != "" {
		return "", errors.New("location: a replay mark is not a digest")
	}
	return filepath.Join(folder, key), nil
}

// The audit events of the location routes.
const (
	EventLocationCreated     = "location-created"
	EventEnvironmentAttached = "environment-attached"
	EventLocationRefused     = "location-refused"
	EventLocationFailed      = "location-driver-failed"
)

// AuditRecord is one audit line of a location call: when, the event, the refusal code if any, the location and the
// environments the call was for, the key id that signed, the person's pseudonymous id and the digest of the request.
// It never holds key material, a memory key, a driver error or a body's contents.
type AuditRecord struct {
	At           time.Time `json:"at"`
	Event        string    `json:"event"`
	Code         string    `json:"code,omitempty"`
	Location     string    `json:"location,omitempty"`
	Environments []string  `json:"environments,omitempty"`
	KeyID        string    `json:"key_id,omitempty"`
	Person       string    `json:"person,omitempty"`
	Digest       string    `json:"digest,omitempty"`
}

// AuditLog appends location audit records as JSON lines to one writer, such as the append-only audit file on the
// state volume.
type AuditLog struct {
	W  io.Writer
	mu sync.Mutex
}

// Record appends one record as a single line, in UTC.
func (a *AuditLog) Record(record AuditRecord) error {
	line := record
	line.At = record.At.UTC()
	raw, err := json.Marshal(line)
	if err != nil {
		return fmt.Errorf("encoding a location audit record: %w", err)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, err := a.W.Write(append(raw, '\n')); err != nil {
		return fmt.Errorf("writing a location audit record: %w", err)
	}
	return nil
}

// who fills the signer of a record: the first key id and the first person.
func who(record AuditRecord, by seams.SignedBy) AuditRecord {
	if len(by.KeyIDs) > 0 {
		record.KeyID = by.KeyIDs[0]
	}
	if len(by.Persons) > 0 {
		record.Person = by.Persons[0]
	}
	return record
}
