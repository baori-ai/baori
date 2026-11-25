package licence

import (
	"context"
	"encoding/base64"
	"errors"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
)

// The settings the guard reads its permission snapshot by: the Egret connector's state file, on a volume both share,
// holding the snapshot the connector last applied, and Egret's document key, its key id and the scheme its key entry
// declares, which the signature is checked with. The connector reads the same settings.
const (
	ConnectorState = "BAORI_CONNECTOR_STATE"
	DocumentKey    = "BAORI_EGRET_DOCUMENT_KEY"
	DocumentKid    = "BAORI_EGRET_DOCUMENT_KID"
	DocumentScheme = "BAORI_EGRET_DOCUMENT_SCHEME"
)

// DefaultKid is the key id Egret's document key is pinned under when DocumentKid is not set, as on the connector.
const DefaultKid = "egret-1"

// Held is the permission snapshot the Egret connector last applied, read from its state and verified again against
// Egret's pinned document key before a grant in it counts: the guard trusts no file for what only a signature says.
// The snapshot is a DSSE envelope with the permission-snapshot payload type, checked for signature, shape and window;
// a compact JWS is refused. No state, or a state holding no snapshot, is no snapshot; a snapshot whose signature or
// shape does not check is held but unsigned, and a signed one outside its window is held but expired.
type Held struct {
	State egret.Store
	Key   egret.Pinned
}

var _ Source = Held{}

// Snapshot reads the held permission snapshot and verifies it at now.
func (h Held) Snapshot(_ context.Context, now time.Time) (Snapshot, bool, error) {
	if h.State == nil {
		return Snapshot{}, false, nil
	}
	state, err := h.State.Load()
	if err != nil {
		return Snapshot{}, false, err
	}
	envelope := state.Held.SnapshotToken
	if envelope == "" {
		return Snapshot{}, false, nil
	}
	return h.verified(envelope, now), true, nil
}

// verified checks a snapshot envelope under Egret's pinned key: one whose window has passed reads as signed but
// lapsed, and any other refusal reads as unsigned.
func (h Held) verified(envelope string, now time.Time) Snapshot {
	var document egret.PermissionSnapshot
	_, err := egret.VerifyDocument(h.Key, dsse.PayloadTypeC9PermissionSnapshot, envelope, now, &document)
	switch {
	case errors.Is(err, egret.ErrWindow):
		return Snapshot{Signed: true, Lapsed: true}
	case err != nil:
		return Snapshot{}
	}
	return FromEgret(document, true)
}

// HeldFrom reads the connector's state file and Egret's document key from the settings. With no state file set no
// snapshot is held; with no key, or one that does not parse or fit its scheme, every held snapshot reads as unsigned.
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

func pinned(env func(string) string) egret.Pinned {
	der, err := base64.StdEncoding.DecodeString(egret.Secret(env, DocumentKey))
	if err != nil || len(der) == 0 {
		return egret.Pinned{}
	}
	public, err := egret.ParsePublicKey(der)
	if err != nil {
		return egret.Pinned{}
	}
	scheme := dsse.Scheme(or(env(DocumentScheme), string(dsse.SchemeECDSAP256SHA256)))
	key := dsse.Key{ID: or(env(DocumentKid), DefaultKid), Scheme: scheme, Public: public}
	set, err := egret.NewPinnedKeys(nil, key)
	if err != nil {
		return egret.Pinned{}
	}
	return set
}

func or(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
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
