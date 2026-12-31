package location

import (
	"context"
	"crypto"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// SignerKind is whose key signed a gate request.
type SignerKind string

// The two signers a gate request may have: Egret's gate key, pinned on this server, and a person's key of the trust
// policy in force.
const (
	SignerEgret  SignerKind = "egret"
	SignerPerson SignerKind = "person"
)

// GateKeys are Egret's gate keys this server pins, one or two while a rotation overlaps. They verify a gate request
// and nothing else. The zero value trusts none, so every request Egret signs is refused.
type GateKeys struct {
	keys []dsse.Key
	set  *dsse.KeySet
}

// NewGateKeys pins Egret's gate keys.
func NewGateKeys(keys ...dsse.Key) (GateKeys, error) {
	if len(keys) == 0 {
		return GateKeys{}, nil
	}
	set, err := dsse.NewKeySet(keys...)
	return GateKeys{keys: slices.Clone(keys), set: set}, err
}

// Holds says whether a public key is one of the gate keys, whatever id it is known under.
func (g GateKeys) Holds(public crypto.PublicKey) bool {
	known, ok := public.(interface {
		Equal(other crypto.PublicKey) bool
	})
	return ok && slices.ContainsFunc(g.keys, func(key dsse.Key) bool { return known.Equal(key.Public) })
}

// signs gives the id of the gate key that signed a bundle of the payload type.
func (g GateKeys) signs(bundle []byte, pt dsse.PayloadType) (string, bool) {
	if g.set == nil {
		return "", false
	}
	_, ids, err := dsse.VerifyBundle(bundle, g.set, string(pt))
	if err != nil || len(ids) == 0 {
		return "", false
	}
	return ids[0], true
}

// NowhereElse is the policy signer check of every route but the operations one: a document a gate key signed is refused
// as signer-not-trusted, also when the trust policy lists that key.
func (g GateKeys) NowhereElse(next seams.PolicySigners) seams.PolicySigners {
	return func(ctx context.Context, bundle []byte, pt dsse.PayloadType) (seams.SignedBy, error) {
		if _, ours := g.signs(bundle, pt); ours {
			return seams.SignedBy{}, errors.Join(chain.Refuse(chain.CodeSignerNotTrusted), seams.ErrGateKey)
		}
		return next(ctx, bundle, pt)
	}
}

// caller is who signed a gate request.
type caller struct {
	kind SignerKind
	key  string
	by   seams.SignedBy
}

// callerOf proves who signed a gate request: a person's key of the trust policy, else Egret's gate key. A key that is
// both is trusted as neither, so a policy that lists the gate key gives Egret nothing. With a trust policy that cannot
// be read Egret's own key still passes.
func (o OperationsOptions) callerOf(ctx context.Context, bundle []byte) (caller, string) {
	by, err := o.signedBy(ctx, bundle)
	if err == nil {
		if slices.ContainsFunc(by.Policy.Keys, func(key contract.TrustPolicyKeysItem) bool { return o.isGateKey(by, key) }) {
			return caller{}, chain.CodeSignerNotTrusted
		}
		who := caller{kind: SignerPerson, by: by}
		if len(by.KeyIDs) > 0 {
			who.key = by.KeyIDs[0]
		}
		return who, ""
	}
	if key, ok := o.Egret.signs(bundle, dsse.PayloadTypeGateRequest); ok {
		return caller{kind: SignerEgret, key: key}, ""
	}
	return caller{}, signerCode(err)
}

func (o OperationsOptions) signedBy(ctx context.Context, bundle []byte) (seams.SignedBy, error) {
	if o.Signers == nil {
		return seams.SignedBy{}, chain.Refuse(chain.CodeSignerNotTrusted)
	}
	return o.Signers(ctx, bundle, dsse.PayloadTypeGateRequest)
}

// isGateKey says whether a policy key that signed is also one of Egret's gate keys.
func (o OperationsOptions) isGateKey(by seams.SignedBy, key contract.TrustPolicyKeysItem) bool {
	if !slices.Contains(by.KeyIDs, string(key.KeyID)) {
		return false
	}
	public, err := PolicyKey(key)
	return err != nil || o.Egret.Holds(public)
}

// PolicyKey reads the public key of a trust policy entry.
func PolicyKey(key contract.TrustPolicyKeysItem) (crypto.PublicKey, error) {
	der, err := base64.StdEncoding.DecodeString(key.PublicKey)
	if err != nil {
		return nil, errors.New("location: a key of the trust policy is not base64")
	}
	return egret.ParsePublicKey(der)
}

// personOnly are the operations Egret may never ask.
func personOnly(operation string) bool {
	return slices.Contains([]string{OpStopRelease, OpPinnedChoose, OpAccessRestore}, operation)
}

// mayAsk says whether the caller may ask the operation on the environment, or gives the refusal. Egret may ask all but
// the operations a person alone may, and may remove staging only. A person's key passes as the trust policy says for
// the environment: production, and giving Egret its access back, need a present person.
func (c caller) mayAsk(operation, environment string, production bool) string {
	if c.kind == SignerEgret {
		switch {
		case personOnly(operation):
			return chain.CodeGateCallerNotAllowed
		case operation == OpRunningRemove && production:
			return chain.CodeLocationNeedsPerson
		}
		return ""
	}
	switch operation {
	case OpAccessEnd:
		if !signedWith(c.by, false) {
			return chain.CodeGateCallerNotAllowed
		}
		return ""
	case OpAccessRestore:
		environment, production = Production, true
	}
	covered := contract.LocationRequestLocationEnvironmentDef{Name: environment, Production: production}
	code := allowed(c.by, []contract.LocationRequestLocationEnvironmentDef{covered})
	if code == chain.CodeSignerNotTrusted {
		return chain.CodeGateCallerNotAllowed
	}
	return code
}

// prove reads the body and proves who signed it. A request nobody trusted signed is not audited, so no stranger can
// fill the audit.
func (h *operations) prove(r *http.Request, c *asked) string {
	if !locationName.MatchString(c.location) {
		return chain.CodeLocationOtherLocation
	}
	if !mediaIs(r.Header.Get("Content-Type")) {
		return chain.CodeWrongMediaType
	}
	raw, err := io.ReadAll(r.Body)
	switch {
	case chain.IsTooLarge(err):
		return chain.CodeBodyTooLarge
	case err != nil:
		return chain.CodeBadBundle
	}
	payload, ok := signedPayload(raw, dsse.PayloadTypeGateRequest)
	if !ok {
		return chain.CodeBadBundle
	}
	who, code := h.o.callerOf(r.Context(), raw)
	c.who, c.payload, c.digest = who, payload, digestOf(payload)
	return code
}

// permitted reads the attachment, which says whether the environment is production, and whether the caller may ask.
func (h *operations) permitted(c *asked) string {
	if code := h.ended(c); code != "" {
		return code
	}
	if c.environment != "" {
		var err error
		if h.o.Attached == nil {
			return chain.CodeStateNotWritable
		}
		if c.attachment, c.attached, err = h.o.Attached.Of(c.location, c.environment); err != nil {
			return chain.CodeStateNotWritable
		}
	}
	production := c.environment == Production || (c.attached && c.attachment.production())
	return c.who.mayAsk(c.operation, c.environment, production)
}
