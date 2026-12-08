package memory

import (
	"errors"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
)

// ErrEmptyKey marks a memory key with no bytes, which derives nothing. Its sentence names no key material.
var ErrEmptyKey = errors.New("the memory key is empty; set BAORI_MEMORY_KEY to a key of at least 32 bytes")

const (
	sealLabel   = "baori memory seal key v1"
	digestLabel = "baori memory subject digest key v1"
	inputLabel  = "baori run input seal key v1"
	signInLabel = "baori connection sign-in seal key v1"
	ticketLabel = "baori slow tool ticket key v1"
)

// Keys are the keys the guard derives from one memory key, each the mac job (HMAC-SHA256) of its own label, so a
// subject digest never relates to the key that seals personal fields, a stored run input, a connection sign-in or a
// slow tool ticket.
type Keys struct {
	Seal   []byte
	Digest []byte
	Input  []byte
	SignIn []byte
	Ticket []byte
}

// DeriveChecked gives the sealing key, the subject digest key, the run input key, the sign-in key and the ticket key
// of a memory key, or ErrEmptyKey when the key has no bytes. The derivation is the mac job over each label,
// byte-identical to the HMAC-SHA256 it always was, so stored digests and sealed values still match.
func DeriveChecked(root []byte) (Keys, error) {
	var keys Keys
	for _, step := range []struct {
		into  *[]byte
		label string
	}{
		{&keys.Seal, sealLabel},
		{&keys.Digest, digestLabel},
		{&keys.Input, inputLabel},
		{&keys.SignIn, signInLabel},
		{&keys.Ticket, ticketLabel},
	} {
		key, err := cryptojob.MAC(cryptojob.RawSecret(root), []byte(step.label))
		if err != nil {
			return Keys{}, ErrEmptyKey
		}
		*step.into = key
	}
	return keys, nil
}

// Derive is DeriveChecked for a memory key that is never empty (LiveKey refuses one). An empty one is a programming
// error and panics with ErrEmptyKey's sentence, which names no key material; a caller that reads a key from a
// person's settings uses DeriveChecked.
func Derive(root []byte) Keys {
	keys, err := DeriveChecked(root)
	if err != nil {
		panic("memory key derivation: " + err.Error()) //nolint:forbidigo // an empty memory key is a build bug
	}
	return keys
}
