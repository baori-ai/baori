package apply

import (
	"errors"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/dsse/keyless"
	"github.com/baori-ai/baori/runtime/internal/egret"
)

// TrustedRoot is the Sigstore trusted root keyless checks run against.
type TrustedRoot = keyless.TrustedRoot

// InForce is the trusted root in force for a state: the root a refresh installed and persisted, unless the shipped
// root has a strictly higher serial. A persisted root that no longer reads is nil, never the shipped root, so the root
// in force never moves back to a lower serial; no root at all is nil too, and a keyless check fails closed.
func (p *Pipeline) InForce(state egret.State) *TrustedRoot {
	root, _ := p.inForce(state)
	return root
}

// inForce is InForce with the reason a saved root was dropped: trusted-root-unreadable when its bytes do not load.
func (p *Pipeline) inForce(state egret.State) (*TrustedRoot, error) {
	shipped := p.Root
	if shipped == nil {
		shipped, _ = keyless.Shipped()
	}
	if len(state.TrustedRoot) == 0 {
		return keyless.InForce(shipped, nil), nil
	}
	persisted, err := keyless.LoadTrustedRoot(state.TrustedRoot)
	if err != nil {
		return nil, egret.ErrRootUnreadable
	}
	return keyless.InForce(shipped, persisted), nil
}

// refreshRoot follows a desired state's trusted_root_ref. A reference no newer than the root in force needs nothing.
// A newer one is accepted only from the reply's trusted-root envelope, signed by a key the root in force names, with a
// strictly higher serial and a future expiry (keyless.Refresh), and whose exact bytes have the referenced digest and
// serial; otherwise the desired state is refused with the dsse code and the root in force stays. A saved root that does
// not read refuses every desired state with trusted-root-unreadable. It gives the root bytes to persist.
func (p *Pipeline) refreshRoot(state egret.State, ref egret.RootRef, offer, hash string) ([]byte, string) {
	current, err := p.inForce(state)
	if err != nil {
		return state.TrustedRoot, p.refuse(hash, ClassSignature, egret.ErrRootUnreadable.Code)
	}
	if current != nil && ref.Serial <= current.Serial() {
		return state.TrustedRoot, ""
	}
	if current == nil {
		return state.TrustedRoot, p.refuse(hash, ClassSignature, string(dsse.CodeTrustedRootExpired))
	}
	if offer == "" {
		return state.TrustedRoot, p.refuse(hash, ClassSignature, string(dsse.CodeTrustedRootOlder))
	}
	offered, err := current.Refresh([]byte(offer), p.Clock.Now())
	if err != nil {
		class, code := classOf(signatureOf(err))
		return state.TrustedRoot, p.refuse(hash, class, code)
	}
	if offered.Digest() != ref.Digest || offered.Serial() != ref.Serial {
		return state.TrustedRoot, p.refuse(hash, ClassSignature, string(dsse.CodeTrustedRootOlder))
	}
	return offered.Bytes(), ""
}

func signatureOf(err error) error {
	var refusal *dsse.Refusal
	if errors.As(err, &refusal) {
		return egret.Refusal{Code: string(refusal.Code)}
	}
	return egret.Refusal{Code: string(dsse.CodeTrustedRootOlder)}
}
