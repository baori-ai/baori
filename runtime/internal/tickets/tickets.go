// Package tickets mints and opens the signed one-time addresses a slow tool's outside job posts its answer to. A
// token is the readable ref of the run, step path, attempt and deadline it answers, with its HMAC-SHA256 under the
// ticket key, so the address is a bearer secret: it is never logged, and a token that does not open says nothing of
// why.
package tickets

import (
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
)

// Path is where the front door routes ticket answers.
const Path = "/tickets/"

// ErrUnknown marks a token that is malformed, altered or signed with another key. It answers a bare 404.
var ErrUnknown = errors.New("no such ticket")

// ErrExpired marks a ticket whose deadline has passed. It answers 410 ticket_expired.
var ErrExpired = errors.New("ticket_expired")

// Ref is what a ticket answers: one attempt of one step of one run, until its deadline.
type Ref struct {
	RunID    string    `json:"r"`
	Path     string    `json:"p"`
	Attempt  int       `json:"a"`
	Deadline time.Time `json:"-"`
}

type wireRef struct {
	Ref
	Until int64 `json:"d"`
}

// Mint gives the ticket address of a ref on the front door base.
func Mint(key []byte, base string, ref Ref) string {
	return strings.TrimRight(base, "/") + Path + Token(key, ref)
}

// Token gives the signed token of a ref, its deadline kept to the second. A key the mac job refuses, an empty one,
// gives a token with no signature, which never opens.
func Token(key []byte, ref Ref) string {
	data, _ := json.Marshal(wireRef{Ref: ref, Until: ref.Deadline.Unix()})
	body := base64.RawURLEncoding.EncodeToString(data)
	return body + "." + base64.RawURLEncoding.EncodeToString(sign(key, body))
}

// Open checks a token's signature over every field of its ref, in constant time, then its deadline at now.
func Open(key []byte, token string, now time.Time) (Ref, error) {
	body, signature, found := strings.Cut(token, ".")
	got, err := base64.RawURLEncoding.DecodeString(signature)
	want := sign(key, body)
	if !found || err != nil || len(want) == 0 || subtle.ConstantTimeCompare(got, want) != 1 {
		return Ref{}, ErrUnknown
	}
	data, err := base64.RawURLEncoding.DecodeString(body)
	var read wireRef
	if err != nil || json.Unmarshal(data, &read) != nil || read.RunID == "" || read.Path == "" {
		return Ref{}, ErrUnknown
	}
	ref := read.Ref
	ref.Deadline = time.Unix(read.Until, 0).UTC()
	if !now.Before(ref.Deadline) {
		return ref, ErrExpired
	}
	return ref, nil
}

// OpenUnder opens a token under the first of the keys that signed it: the current ticket key, then the one before a
// memory key rotation, so a ticket issued before the rotation still verifies after it.
func OpenUnder(keys [][]byte, token string, now time.Time) (Ref, error) {
	for _, key := range keys {
		if ref, err := Open(key, token, now); !errors.Is(err, ErrUnknown) {
			return ref, err
		}
	}
	return Ref{}, ErrUnknown
}

// sign is the mac job (HMAC-SHA256) of the body under the ticket key, byte-identical to the stamp it always was. A key
// the job refuses gives no signature, which Open never accepts.
func sign(key []byte, body string) []byte {
	stamp, err := cryptojob.MAC(cryptojob.RawSecret(key), []byte(body))
	if err != nil {
		return nil
	}
	return stamp
}
