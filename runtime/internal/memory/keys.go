package memory

import "github.com/baori-ai/baori/runtime/internal/cryptojob"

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

// Derive gives the sealing key, the subject digest key, the run input key, the sign-in key and the ticket key of a
// memory key. The derivation is the mac job over each label, byte-identical to the HMAC-SHA256 it always was, so stored
// digests and sealed values still match. A memory key is never empty (LiveKey refuses one); an empty one is a
// programming error and panics with the job's sentence, which names no key material.
func Derive(root []byte) Keys {
	return Keys{
		Seal: derived(root, sealLabel), Digest: derived(root, digestLabel), Input: derived(root, inputLabel),
		SignIn: derived(root, signInLabel), Ticket: derived(root, ticketLabel),
	}
}

func derived(root []byte, label string) []byte {
	key, err := cryptojob.MAC(cryptojob.RawSecret(root), []byte(label))
	if err != nil {
		panic("memory key derivation: " + err.Error()) //nolint:forbidigo // an empty memory key is a build bug
	}
	return key
}
