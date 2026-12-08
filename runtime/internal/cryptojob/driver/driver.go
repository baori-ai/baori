// Package driver holds the driver interfaces (FR-46): one driver per algorithm name, registered from the driver's
// init function. Register, Lookup and Registered live in registry.go:
//
//	func Register(d Driver)                  // panics on a duplicate name
//	func Lookup(name string) (Driver, bool)
//	func Registered(name string) bool
//
// A driver wraps Go's crypto packages; it never holds a key between calls and never logs one.
package driver

import "io"

// Driver is any algorithm driver; Name is the algorithm name the suite uses, such as ml-dsa-65.
type Driver interface {
	Name() string
}

// SignDriver signs and verifies. ML-DSA-65 is pure ML-DSA with an empty context string; ECDSA signatures are ASN.1
// DER over SHA-256. Fits reports whether public is a well-formed public key of this algorithm.
type SignDriver interface {
	Driver
	NewKey(r io.Reader) (private, public []byte, err error)
	Sign(private, msg []byte) ([]byte, error)
	Verify(public, msg, sig []byte) error
	Fits(public []byte) bool
}

// SealDriver seals and opens with additional data. CipherID is the byte the sealed format writes; it is never reused.
type SealDriver interface {
	Driver
	CipherID() byte
	KeySize() int
	NonceSize() int
	Seal(key, nonce, plaintext, ad []byte) ([]byte, error)
	Open(key, nonce, ciphertext, ad []byte) ([]byte, error)
}

// MACDriver computes a message authentication code; the mac and keyedDigest jobs use it.
type MACDriver interface {
	Driver
	MAC(key, msg []byte) []byte
}

// KDFDriver derives n bytes from a secret.
type KDFDriver interface {
	Driver
	Derive(secret, salt []byte, info string, n int) ([]byte, error)
}

// DigestDriver computes an unkeyed digest.
type DigestDriver interface {
	Driver
	Digest(msg []byte) []byte
}
