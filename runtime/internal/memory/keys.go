package memory

import (
	"crypto/hmac"
	"crypto/sha256"
)

const (
	sealLabel   = "baori memory seal key v1"
	digestLabel = "baori memory subject digest key v1"
)

// Keys are the two keys the guard derives from one memory key, each an HMAC-SHA256 of its own label, so a subject
// digest never relates to the key that seals personal fields.
type Keys struct {
	Seal   []byte
	Digest []byte
}

// Derive gives the sealing key and the subject digest key of a memory key.
func Derive(root []byte) Keys {
	return Keys{Seal: derived(root, sealLabel), Digest: derived(root, digestLabel)}
}

func derived(root []byte, label string) []byte {
	mac := hmac.New(sha256.New, root)
	mac.Write([]byte(label))
	return mac.Sum(nil)
}
