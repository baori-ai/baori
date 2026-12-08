// Package memorytest gives tests the memory key derivation and subject digest with a refusal failing the test, so a
// test reads a digest in one line and a broken crypto suite stops it with the job's own sentence.
package memorytest

import (
	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

// T is what the helpers need from a test: testing.TB and suite.T both have it.
type T interface {
	Helper()
	Fatal(args ...any)
}

// Digest is memory.Digest, failing the test on a refusal.
func Digest(t T, key []byte, kind, id string) string {
	t.Helper()
	digest, err := memory.Digest(key, kind, id)
	if err != nil {
		t.Fatal(err)
	}
	return digest
}

// Derive is memory.Derive, failing the test on a refusal.
func Derive(t T, root []byte) memory.Keys {
	t.Helper()
	keys, err := memory.Derive(root)
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

// Fingerprint is subjects.Fingerprint, failing the test on a refusal.
func Fingerprint(t T, salt []byte, kind, digest string) contract.Digest {
	t.Helper()
	fingerprint, err := subjects.Fingerprint(salt, kind, digest)
	if err != nil {
		t.Fatal(err)
	}
	return fingerprint
}
