package memory

import (
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// DefaultTenant is the one tenant of an installation until multi-tenancy ships. The guard stamps it on every key; the
// worker never supplies it (rule 6).
const DefaultTenant = "default"

// NoSubject is the digest of the one record of a memory that has no subject (rule 4).
const NoSubject = "-"

// ErrSubject marks a subject the guard refused: one read from an untrusted value (ruling B), or no usable id.
var ErrSubject = errors.New("the memory subject is refused")

// DigestChecked is what events, logs and keys carry instead of a subject id (rule 5): an HMAC of the kind and the id
// under the guard's key, so the same subject has the same digest and the id cannot be read back. It is the keyedDigest
// job, byte-identical to the HMAC-SHA256 it always was. An empty key gives ErrEmptyKey rather than give every subject
// one digest.
func DigestChecked(key []byte, kind, id string) (string, error) {
	tag, err := cryptojob.KeyedDigest(cryptojob.RawSecret(key), []byte(kind+"\x00"+id))
	if err != nil {
		return "", ErrEmptyKey
	}
	return "hmac-sha256:" + hex.EncodeToString(tag), nil
}

// Digest is DigestChecked for a key every caller has already refused when empty. An empty one is a programming error
// and panics with ErrEmptyKey's sentence rather than give every subject one digest.
func Digest(key []byte, kind, id string) string {
	digest, err := DigestChecked(key, kind, id)
	if err != nil {
		panic("memory subject digest: " + err.Error()) //nolint:forbidigo // every caller refuses an empty key first
	}
	return digest
}

// KeyOf is the key of a record, the tenant stamped by the guard.
func KeyOf(memory, kind, digest string) wire.Key {
	return wire.Key{Tenant: DefaultTenant, Memory: memory, SubjectKind: kind, SubjectDigest: digest}
}

// SubjectOf is the subject id an .about() gave: a string or a whole number. Anything else names no subject, and the
// sentence never quotes the value.
func SubjectOf(memory string, value any) (string, error) {
	switch typed := value.(type) {
	case string:
		if strings.TrimSpace(typed) != "" {
			return typed, nil
		}
	case float64:
		if typed == float64(int64(typed)) {
			return strconv.FormatInt(int64(typed), 10), nil
		}
	}
	return "", fmt.Errorf("%w: the .about() of %s gave no id; give it a stable id, a string or a whole number",
		ErrSubject, memory)
}

// UntrustedSubject is the sentence of ruling B: only a trusted value may name the subject, so a customer cannot ask
// for someone else's notes.
func UntrustedSubject(memory string, reads []string) error {
	return fmt.Errorf("%w: the .about() of %s reads %s, which is untrusted, and only a trusted value may name the "+
		"subject; read an id or a fixed choice, such as a customer id the application gives", ErrSubject, memory,
		strings.Join(reads, ", "))
}
