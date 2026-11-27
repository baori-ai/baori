package gate

import (
	"context"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// The exported names the gate gains on the runtime road (FR-12), frozen here before the slices that own them start.
// Each body is a one-line delegation to an unexported function in the owning slice's file, which the slice replaces:
// checkLimits (gate/limits.go), pausedFromProduction (gate/production.go) and kindOf (gate/keys.go) are slice D's;
// goLiveConfirmed (gate/approval.go) and admittedSince (gate/ledger.go) are slice E's. Until a slice lands its body,
// the function answered a not-built error, so nothing ran on a check that did not exist yet; every body has landed.

// CheckLimits refuses an environment beyond the trust policy's limits.max_environments with
// plan-limit-environments; a policy with no limits is unlimited.
func CheckLimits(policy contract.TrustPolicy, environment string) error {
	return checkLimits(policy, environment)
}

// PausedFromProduction refuses a production release or approval signed by a key paused while its removal waits to be
// final, with key-paused-removal.
func (g *Gate) PausedFromProduction(ctx context.Context, keyIDs []string) error {
	return g.pausedFromProduction(ctx, keyIDs)
}

// KindOf is the signer kind of the keys that signed a release: a person with a presence key, the test key or CI.
func KindOf(policy contract.TrustPolicy, keyIDs []string, ci bool) seams.SignerKind {
	return kindOf(policy, keyIDs, ci)
}

// GoLiveConfirmed refuses a production release a person has not confirmed with the server passkey on the Go live
// page, with golive-no-passkey.
func (g *Gate) GoLiveConfirmed(ctx context.Context, releaseDigest string) error {
	return g.goLiveConfirmed(ctx, releaseDigest)
}

// AdmittedSince lists the releases admitted for an environment since its last person-signed one.
func (l *Ledger) AdmittedSince(environment string) ([]Admitted, error) {
	return l.admittedSince(environment)
}

// productionChecks runs the production admission in its fixed order: the plan limits, then the team-of-two pause,
// then the existing Touch ID approval check, then the Go live confirmation. A policy with no limits skips the first,
// a gate with no paused keys the second and one with no Go live confirmations the last.
func (g *Gate) productionChecks(ctx context.Context, in productionInput) (approval, error) {
	if current := in.pols.current.Policy; current.Limits != nil {
		if err := CheckLimits(current, g.opts.Environment); err != nil {
			return approval{}, err
		}
	}
	if g.opts.Paused != nil {
		if err := g.PausedFromProduction(ctx, productionSigners(in)); err != nil {
			return approval{}, err
		}
	}
	approved, err := g.production(in)
	if err != nil {
		return approval{}, err
	}
	if g.opts.GoLive != nil {
		if err := g.GoLiveConfirmed(ctx, chain.DigestOf(in.rel.payload)); err != nil {
			return approval{}, err
		}
	}
	return approved, nil
}

// productionSigners lists the key ids that signed a production release and its approval statement under the current
// policy. A bundle that does not verify adds none; the Touch ID check refuses it with its own code.
func productionSigners(in productionInput) []string {
	ids, _ := keysOf(in.rel.bundle, in.pols, []string{chain.ScopeStrict, chain.ScopeTest})
	approvers, _, err := strictPresence(in.approval, in.pols.current)
	if err != nil {
		return ids
	}
	for _, id := range approvers {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}
