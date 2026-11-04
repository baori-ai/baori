// Package bind holds the pure parts of an approval binding: the digest of a write's input and the check that the input
// about to be sent is the one a person approved.
package bind

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// Digest gives the sha256 of a value's canonical JSON, with its keys sorted at every level.
func Digest(value any) (string, error) {
	canonical, err := canonicalJSON(value)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(canonical)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func canonicalJSON(value any) ([]byte, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("the input cannot be written as JSON: %w", err)
	}
	var decoded any
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, fmt.Errorf("the input cannot be read back: %w", err)
	}
	return json.Marshal(decoded)
}
