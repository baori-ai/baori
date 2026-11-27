package main

import (
	"context"
	"encoding/json"
	"slices"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
	"github.com/baori-ai/baori/runtime/internal/egret/golive"
	"github.com/baori-ai/baori/runtime/internal/egret/policyapi"
	"github.com/baori-ai/baori/runtime/internal/egret/road"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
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

// goLiveRunner is the desired runner the road hands uploads to: the apply pipeline's runner, keeping each production
// upload that waits for its Go live confirmation so the confirmation runs it, with no second upload.
type goLiveRunner struct {
	inner    seams.DesiredRunner
	waiting  *waitingUploads
	progress *road.Progress
}

// runner is the pipeline's desired runner with the waiting production uploads kept.
func (r *roadParts) runner(pipe *apply.Pipeline) *goLiveRunner {
	return &goLiveRunner{inner: pipe.Desired(), waiting: r.waiting, progress: r.progress}
}

// Run runs an upload and keeps it while it waits for its Go live confirmation.
func (g *goLiveRunner) Run(ctx context.Context, up seams.DesiredUpload) seams.Outcome {
	outcome := g.inner.Run(ctx, up)
	if outcome.Pending {
		g.waiting.hold(up)
	}
	return outcome
}

// confirmed runs the upload a person confirmed on the Go live page; the gate now finds the confirmation.
func (g *goLiveRunner) confirmed(ctx context.Context, c seams.Confirmation) {
	up, ok := g.waiting.take(c.ReleaseDigest)
	if !ok {
		return
	}
	outcome := g.inner.Run(ctx, up)
	g.progress.Set(up.Environment, c.ReleaseDigest, outcome.Stage)
	if outcome.Pending {
		g.waiting.hold(up)
	}
}

// coSigned is when the Touch ID approval statement of a waiting release was issued, for the Go live page.
func (g *goLiveRunner) coSigned(_ context.Context, releaseDigest string) (time.Time, bool) {
	up, ok := g.waiting.get(releaseDigest)
	if !ok || len(up.ApprovalBundle) == 0 {
		return time.Time{}, false
	}
	envelope, err := dsse.EnvelopeOfBundle(up.ApprovalBundle)
	if err != nil {
		return time.Time{}, false
	}
	payload, ok := dsse.StrictBase64(envelope.Payload)
	var statement contract.ApprovalStatement
	if !ok || json.Unmarshal(payload, &statement) != nil {
		return time.Time{}, false
	}
	issued, err := time.Parse(time.RFC3339, string(statement.IssuedAt))
	return issued, err == nil
}

// waitingUploads are the production uploads waiting for their Go live confirmation, by release digest, in memory: a
// restart forgets them and the laptop sends the release again.
type waitingUploads struct {
	mu   sync.Mutex
	held map[string]seams.DesiredUpload
}

// maxWaiting bounds the uploads kept waiting; the oldest goes first.
const maxWaiting = 8

func (u *waitingUploads) hold(up seams.DesiredUpload) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if len(u.held) >= maxWaiting {
		for digest := range u.held {
			delete(u.held, digest)
			break
		}
	}
	u.held[up.Desired.ReleaseDigest] = up
}

func (u *waitingUploads) get(digest string) (seams.DesiredUpload, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	up, ok := u.held[digest]
	return up, ok
}

func (u *waitingUploads) take(digest string) (seams.DesiredUpload, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	up, ok := u.held[digest]
	delete(u.held, digest)
	return up, ok
}
