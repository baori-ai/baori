package auditfeed

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

// genesisPrefix starts the text a company's genesis hash is taken over, as Egret's ChainHasher::genesis writes it.
const genesisPrefix = "egret-audit-genesis:"

// Genesis is the previous_hash of a company's first event: the SHA-256 of the prefix and the lowercase company ULID.
func Genesis(company string) string {
	sum := sha256.Sum256([]byte(genesisPrefix + strings.ToLower(company)))
	return hex.EncodeToString(sum[:])
}

// Canonical is the RFC 8785 form Egret's ChainHasher::canonical hashes for one event of a company: the thirteen hashed
// fields with their keys sorted, no white space, an empty codes list written as null. The ULID is not hashed.
func Canonical(company string, e egret.AuditEvent) []byte {
	codes := "null"
	if len(e.Codes) > 0 {
		quoted := make([]string, len(e.Codes))
		for i, code := range e.Codes {
			quoted[i] = quote(code)
		}
		codes = "[" + strings.Join(quoted, ",") + "]"
	}
	members := []string{
		`"actor_id":` + nullable(e.ActorID), `"actor_kind":` + quote(e.ActorKind), `"code":` + quote(e.Code),
		`"codes":` + codes, `"company":` + quote(strings.ToLower(company)), `"object_id":` + nullable(e.ObjectID),
		`"object_kind":` + nullable(e.ObjectKind), `"previous_hash":` + quote(e.PreviousHash),
		`"reason":` + nullable(e.Reason), `"recorded_at":` + quote(e.RecordedAt),
		`"sequence":` + strconv.FormatInt(e.Sequence, 10), `"subject_id":` + quote(e.SubjectID),
		`"subject_kind":` + quote(e.SubjectKind),
	}
	return []byte("{" + strings.Join(members, ",") + "}")
}

// Hash is the SHA-256 of an event's canonical form in lowercase hex, as Egret's ChainHasher::hash gives it.
func Hash(company string, e egret.AuditEvent) string {
	sum := sha256.Sum256(Canonical(company, e))
	return hex.EncodeToString(sum[:])
}

func nullable(value *string) string {
	if value == nil {
		return "null"
	}
	return quote(*value)
}

// quote writes a string as Egret's Canonical::string does: quote and backslash escaped, the five short control
// escapes, any other control byte as \u00xx, and every other byte as it is.
func quote(value string) string {
	var out strings.Builder
	out.WriteByte('"')
	for i := range len(value) {
		c := value[i]
		switch {
		case c == '"' || c == '\\':
			out.WriteByte('\\')
			out.WriteByte(c)
		case c < 0x20:
			out.WriteString(controlEscape(c))
		default:
			out.WriteByte(c)
		}
	}
	out.WriteByte('"')
	return out.String()
}

func controlEscape(c byte) string {
	switch c {
	case 0x08:
		return `\b`
	case 0x09:
		return `\t`
	case 0x0A:
		return `\n`
	case 0x0C:
		return `\f`
	case 0x0D:
		return `\r`
	default:
		return fmt.Sprintf(`\u%04x`, c)
	}
}

// ConfirmationBytes are the bytes a confirmation's signature covers: the RFC 8785 form of its contract version,
// company, last sequence and last hash. Egret checks the signature over these bytes with the connector's enrolled
// server key.
func ConfirmationBytes(c egret.AuditConfirmation) []byte {
	return []byte(`{"company":` + quote(c.Company) + `,"contract_version":` + quote(c.ContractVersion) +
		`,"last_hash":` + quote(c.LastHash) + `,"last_sequence":` + strconv.FormatInt(c.LastSequence, 10) + `}`)
}

// sign gives a confirmation of a company's stored head, signed with the connector's server key through sign, the
// signature base64url without padding.
func sign(company string, sequence int64, hash string, sign egret.AuditSigner) (*egret.AuditConfirmation, error) {
	c := egret.AuditConfirmation{
		ContractVersion: egret.AuditBatchVersion, Company: company, LastSequence: sequence, LastHash: hash,
	}
	if sign == nil {
		return nil, errors.New("there is no server key to sign the audit confirmation with")
	}
	signature, err := sign(ConfirmationBytes(c))
	if err != nil {
		return nil, err
	}
	c.Signature = base64.RawURLEncoding.EncodeToString(signature)
	return &c, nil
}

// Keeper keeps the last answer to Egret and the sleep notice across a restart, so the same signed confirmation and
// the same asleep_at are sent again.
type Keeper interface {
	Load() (Kept, error)
	Save(k Kept) error
}

// Kept is what a keeper holds: the last answer, nil before any, and the sleep notice in Unix seconds, 0 when none. It
// is one flat JSON object, so a file kept before asleep_at was kept reads as the answer alone.
type Kept struct {
	*egret.AuditConfirmation
	AsleepAt int64 `json:"asleep_at,omitempty"`
}

// File keeps the last answer in one file, written whole through a rename. It holds identifiers, a hash and a
// signature, never an audit event.
type File struct{ Path string }

// Load reads the kept answer and sleep notice; none was kept yet when the file is missing.
func (f File) Load() (Kept, error) {
	raw, err := os.ReadFile(f.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return Kept{}, nil
	}
	if err != nil {
		return Kept{}, err
	}
	var k Kept
	if err := json.Unmarshal(raw, &k); err != nil {
		return Kept{}, fmt.Errorf("the kept audit confirmation in %s is not readable: %w", filepath.Base(f.Path), err)
	}
	return k, nil
}

// Save writes the answer to a temporary file beside the kept one and renames it over, so a crash never leaves half.
func (f File) Save(k Kept) error {
	raw, err := json.Marshal(k)
	if err != nil {
		return err
	}
	temp := f.Path + ".tmp"
	if err := os.WriteFile(temp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(temp, f.Path)
}
