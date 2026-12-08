package apply

import (
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/dsse/keyless"
	"github.com/baori-ai/baori/runtime/internal/egret"
)

// TrustedRoot is the Sigstore trusted root keyless checks run against.
type TrustedRoot = keyless.TrustedRoot

// InForce is the trusted root in force for a state: the root the trusted-root road installed and persisted, unless
// the shipped root has a strictly higher serial. A persisted root that no longer reads is nil, never the shipped root,
// so the root in force never moves back to a lower serial; no root at all is nil too, and a keyless check fails
// closed.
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

// rootCheck checks a desired state's trusted_root_ref against the root in force. A reference no newer than the root
// in force needs nothing; a newer one is refused with trusted-root-older until the person sends that root on the
// trusted-root road, which alone installs a root. A saved root that does not read refuses every desired state with
// trusted-root-unreadable, and no root in force at all with trusted-root-expired, so a keyless check fails closed.
// With Roots set the root in force is the one Roots gives.
func (p *Pipeline) rootCheck(state egret.State, ref egret.RootRef) string {
	current, err := p.inForce(state)
	if p.Roots != nil {
		current, err = p.Roots(), nil
	}
	if err != nil {
		return egret.ErrRootUnreadable.Code
	}
	if current == nil {
		return string(dsse.CodeTrustedRootExpired)
	}
	if ref.Serial > current.Serial() {
		return string(dsse.CodeTrustedRootOlder)
	}
	return ""
}

// CurrentRoot is the trusted root in force now: the one the trusted-root road installed, or the shipped one. The
// connector binds the gate's keyless verifier to it, so an accepted root is used by the next keyless check.
func (p *Pipeline) CurrentRoot() *TrustedRoot {
	p.mu.Lock()
	defer p.mu.Unlock()
	state, err := p.Store.Load()
	if err != nil {
		return nil
	}
	return p.InForce(state)
}

// InstallRoot keeps the exact bytes of a trusted root the trusted-root road accepted in the state, under the same lock
// every apply takes, so no apply writes an older state over it.
func (p *Pipeline) InstallRoot(raw []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	state, err := p.Store.Load()
	if err != nil {
		return err
	}
	state.TrustedRoot = append([]byte(nil), raw...)
	return p.Store.Save(state)
}
