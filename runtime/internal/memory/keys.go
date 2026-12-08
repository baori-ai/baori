package memory

import (
	"errors"
	"fmt"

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

// macJob is the mac job's signature, so a test can give derive one that fails as a suite that is not started does.
type macJob func(cryptojob.SecretKey, []byte) ([]byte, error)

// Derive gives the sealing key, the subject digest key, the run input key, the sign-in key and the ticket key of a
// memory key. The derivation is the mac job over each label, byte-identical to the HMAC-SHA256 it always was, so
// stored digests and sealed values still match. A key with no bytes gives ErrEmptyKey; a mac job that cannot run,
// such as one whose suite is not started, gives that job's own refusal, which names no key material.
func Derive(root []byte) (Keys, error) { return deriveWith(cryptojob.MAC, root) }

func deriveWith(mac macJob, root []byte) (Keys, error) {
	if len(root) == 0 {
		return Keys{}, ErrEmptyKey
	}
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
		key, err := mac(cryptojob.RawSecret(root), []byte(step.label))
		if err != nil {
			return Keys{}, fmt.Errorf("the memory keys could not be derived: %w", err)
		}
		*step.into = key
	}
	return keys, nil
}
