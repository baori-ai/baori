package main

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/golive"
	"github.com/baori-ai/baori/runtime/internal/egret/policyapi"
)

// The roles the Go live page names for each signature.
const (
	roleReleased = "Signed the release"
	roleApproved = "Approved for production"
	// unnamedSigner stands in for a policy key with no label, so a key id is never shown.
	unnamedSigner = "A person in the trust policy"
)

// facts gives the Go live page who signed a waiting release and its approval, by the plain name the policy in force
// gives each key, and what the release can reach in its environment. A release that is not waiting, or a server with
// no policy, shows the digest and environment alone; a signature that no longer holds refuses the page.
func (g *goLiveRunner) facts(p chainParts) func(ctx context.Context, releaseDigest string) (golive.Facts, error) {
	signers := policyapi.Signers(p.policies)
	return func(ctx context.Context, releaseDigest string) (golive.Facts, error) {
		up, ok := g.waiting.get(releaseDigest)
		current, found, err := p.current()
		if err != nil || !ok || !found {
			return golive.Facts{}, err
		}
		trust := current.Policy
		facts := golive.Facts{Services: servicesOf(trust, up.Environment)}
		for _, part := range []struct {
			bundle []byte
			pt     dsse.PayloadType
			role   string
		}{
			{up.ReleaseBundle, dsse.PayloadTypeRelease, roleReleased},
			{up.ApprovalBundle, dsse.PayloadTypeApprovalStatement, roleApproved},
		} {
			if len(part.bundle) == 0 {
				continue
			}
			signed, err := signers(ctx, part.bundle, part.pt)
			if err != nil {
				return golive.Facts{}, err
			}
			at := signedAt(part.bundle)
			for _, id := range signed.KeyIDs {
				facts.Signers = append(facts.Signers, golive.Signer{Name: nameOf(trust, id), Role: part.role, At: at})
			}
		}
		return facts, nil
	}
}

// servicesOf names what an environment of the policy can reach: its systems' hosts, then its domains, each once.
func servicesOf(trust contract.TrustPolicy, environment string) []string {
	rules, ok := trust.Environments[environment]
	if !ok {
		return nil
	}
	var services []string
	add := func(name string) {
		if name != "" && !slices.Contains(services, name) {
			services = append(services, name)
		}
	}
	for _, system := range rules.Reach.Systems {
		add(system.Host)
	}
	for _, domain := range rules.Reach.Domains {
		add(domain)
	}
	return services
}

// nameOf is the plain name the policy gives a key, its label; never the key id.
func nameOf(trust contract.TrustPolicy, keyID string) string {
	for _, key := range trust.Keys {
		if string(key.KeyID) == keyID && key.Label != "" {
			return key.Label
		}
	}
	return unnamedSigner
}

// signedAt is when a release or approval statement says it was made: created_at for a release, issued_at for an
// approval. Zero when neither reads.
func signedAt(bundle []byte) time.Time {
	envelope, err := dsse.EnvelopeOfBundle(bundle)
	if err != nil {
		return time.Time{}
	}
	payload, ok := dsse.StrictBase64(envelope.Payload)
	var times struct {
		CreatedAt string `json:"created_at"`
		IssuedAt  string `json:"issued_at"`
	}
	if !ok || json.Unmarshal(payload, &times) != nil {
		return time.Time{}
	}
	for _, value := range []string{times.CreatedAt, times.IssuedAt} {
		if at, err := time.Parse(time.RFC3339, value); err == nil {
			return at
		}
	}
	return time.Time{}
}
