package licence

import (
	"context"
	"encoding/base64"
	"encoding/json"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

// The settings the guard reads its permission snapshot by: the Egret connector's state file, on a volume both share,
// holding the snapshot the connector last applied, and Egret's document key and key id its signature is checked with.
// The connector reads the same three settings.
const (
	ConnectorState = "BAORI_CONNECTOR_STATE"
	DocumentKey    = "BAORI_EGRET_DOCUMENT_KEY"
	DocumentKid    = "BAORI_EGRET_DOCUMENT_KID"
)

// DefaultKid is the key id Egret's document key is pinned under when DocumentKid is not set, as on the connector.
const DefaultKid = "egret-1"

// Held is the permission snapshot the Egret connector last applied, read from its state and verified again against
// Egret's pinned document key before a grant in it counts: the guard trusts no file for what only a signature says.
// No state, or a state holding no snapshot, is no snapshot; a snapshot whose signature does not check against the key
// is held but unsigned.
type Held struct {
	State egret.Store
	Key   signing.KeyLookup
}

var _ Source = Held{}

// Snapshot reads and verifies the held permission snapshot.
func (h Held) Snapshot(context.Context) (Snapshot, bool, error) {
	if h.State == nil {
		return Snapshot{}, false, nil
	}
	state, err := h.State.Load()
	if err != nil {
		return Snapshot{}, false, err
	}
	token := state.Held.SnapshotToken
	if token == "" {
		return Snapshot{}, false, nil
	}
	document, signed := h.verified(token)
	if !signed {
		return Snapshot{}, true, nil
	}
	return FromEgret(document, true), true, nil
}

// verified reads a snapshot token signed by Egret's pinned key; one that is not reads as held but unsigned.
func (h Held) verified(token string) (egret.PermissionSnapshot, bool) {
	var document egret.PermissionSnapshot
	payload, _, err := signing.VerifyJWT(token, h.Key)
	if err != nil {
		return document, false
	}
	return document, json.Unmarshal(payload, &document) == nil
}

// HeldFrom reads the connector's state file and Egret's document key from the settings. With no state file set no
// snapshot is held; with no key, or one that does not parse, every held snapshot reads as unsigned.
func HeldFrom(env func(string) string) Held {
	held := Held{}
	if env == nil {
		return held
	}
	if path := env(ConnectorState); path != "" {
		held.State = egret.NewFileStore(path)
	}
	held.Key = pinned(env)
	return held
}

func pinned(env func(string) string) signing.KeyLookup {
	der, err := base64.StdEncoding.DecodeString(egret.Secret(env, DocumentKey))
	if err != nil || len(der) == 0 {
		return nil
	}
	public, err := egret.ParsePublicKey(der)
	if err != nil {
		return nil
	}
	kid := env(DocumentKid)
	if kid == "" {
		kid = DefaultKid
	}
	return func(asked string) (signing.JWK, error) {
		if asked != kid {
			return signing.JWK{}, signing.ErrNoKey
		}
		return signing.JWK{Public: public}, nil
	}
}

// Of is Momo's licence check as a guard runs it: over the snapshot HeldFrom reads, in ModeDev only when the guard was
// started under baori dev and in ModeGuard otherwise.
func Of(env func(string) string, dev bool) Checker {
	mode := ModeGuard
	if dev {
		mode = ModeDev
	}
	return Checker{Source: HeldFrom(env), Mode: mode}
}
