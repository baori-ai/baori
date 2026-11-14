package memory

import (
	"crypto/hmac"
	"crypto/sha256"
)

const (
	sealLabel   = "baori memory seal key v1"
	digestLabel = "baori memory subject digest key v1"
	inputLabel  = "baori run input seal key v1"
	signInLabel = "baori connection sign-in seal key v1"
)

// Keys are the four keys the guard derives from one memory key, each an HMAC-SHA256 of its own label, so a subject
// digest never relates to the key that seals personal fields, a stored run input or a connection sign-in.
type Keys struct {
	Seal   []byte
	Digest []byte
	Input  []byte
	SignIn []byte
}

// Derive gives the sealing key, the subject digest key, the run input key and the sign-in key of a memory key.
func Derive(root []byte) Keys {
	return Keys{
		Seal: derived(root, sealLabel), Digest: derived(root, digestLabel), Input: derived(root, inputLabel),
		SignIn: derived(root, signInLabel),
	}
}

func derived(root []byte, label string) []byte {
	mac := hmac.New(sha256.New, root)
	mac.Write([]byte(label))
	return mac.Sum(nil)
}
