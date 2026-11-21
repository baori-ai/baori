package egret

import (
	"crypto"
	"encoding/json"
	"time"

	"github.com/baori-ai/baori/runtime/internal/signing"
)

// Pinned is the set of Egret keys a document is checked against: the document keys by key id, and the root key that
// alone may sign a rotation of the set. The set changes by no other means.
type Pinned struct {
	keys map[string]crypto.PublicKey
	root crypto.PublicKey
}

// NewPinned returns a pinned set over the document keys and the root key.
func NewPinned(root crypto.PublicKey, keys map[string]crypto.PublicKey) Pinned {
	copied := make(map[string]crypto.PublicKey, len(keys))
	for kid, key := range keys {
		copied[kid] = key
	}
	return Pinned{keys: copied, root: root}
}

func (p Pinned) lookup(kid string) (signing.JWK, error) {
	key, ok := p.keys[kid]
	if !ok {
		return signing.JWK{}, ErrRefused
	}
	return signing.JWK{Public: key}, nil
}

// claims are the fields the connector reads from a verified document: its time window and its issue time, which the
// sequence number is built from.
type claims struct {
	signing.Window
	IssuedAt int64 `json:"iat"`
}

// VerifyDocument checks a desired-state document or a permission snapshot: its signature against a pinned key, then its
// time window and that its sequence number is newer than the last applied, in that order. It gives the payload and the
// number. Each refusal is ErrRefused under errors.Is and names its reason: ErrSignature, ErrShape, ErrWindow, ErrReplay
// for the same number as the last applied and ErrOlder for a lower one.
func VerifyDocument(pinned Pinned, token string, now time.Time, last Seq) ([]byte, Seq, error) {
	payload, _, err := signing.VerifyJWT(token, pinned.lookup)
	if err != nil {
		return nil, 0, ErrSignature
	}
	var read claims
	if err := json.Unmarshal(payload, &read); err != nil {
		return nil, 0, ErrShape
	}
	if !read.Within(now) {
		return nil, 0, ErrWindow
	}
	seq := SeqAt(time.Unix(read.IssuedAt, 0))
	if seq == last {
		return nil, 0, ErrReplay
	}
	if !seq.Newer(last) {
		return nil, 0, ErrOlder
	}
	return payload, seq, nil
}

// Rotate returns the pinned set a rotation document names, when the rotation is signed by the root key and its sequence
// number is newer than the last rotation applied. A rotation signed by any other key, or not newer than the last
// applied, is refused and the set is unchanged, so an old rotation cannot reinstate a retired document key. It gives
// the new set and the rotation's sequence number.
func (p Pinned) Rotate(token string, now time.Time, last Seq) (Pinned, Seq, error) {
	rootLookup := func(_ string) (signing.JWK, error) {
		if p.root == nil {
			return signing.JWK{}, ErrRefused
		}
		return signing.JWK{Public: p.root}, nil
	}
	payload, _, err := signing.VerifyJWT(token, rootLookup)
	if err != nil {
		return Pinned{}, 0, ErrRefused
	}
	var rotation struct {
		signing.Window
		Keys     map[string]string `json:"keys"`
		IssuedAt int64             `json:"iat"`
	}
	if err := json.Unmarshal(payload, &rotation); err != nil || !rotation.Within(now) {
		return Pinned{}, 0, ErrRefused
	}
	seq := SeqAt(time.Unix(rotation.IssuedAt, 0))
	if !seq.Newer(last) {
		return Pinned{}, 0, ErrRefused
	}
	rotated, err := p.applyRotation(rotation.Keys)
	if err != nil {
		return Pinned{}, 0, err
	}
	return rotated, seq, nil
}

func (p Pinned) applyRotation(encoded map[string]string) (Pinned, error) {
	keys := make(map[string]crypto.PublicKey, len(encoded))
	for kid, der := range encoded {
		key, err := publicFromDER(der)
		if err != nil {
			return Pinned{}, ErrRefused
		}
		keys[kid] = key
	}
	return Pinned{keys: keys, root: p.root}, nil
}
