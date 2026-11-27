package main

import (
	"net/http"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// @obligation AC-25 AC-21 EF-21
// TestEF21AC25APulledReleaseNeverServesAgainThroughADesiredStateOnTheWiredRoad proves through the real wiring that once
// release A is pulled, a laptop-signed desired state naming A is refused with desired-release-pulled, and still is
// after the connector is wired again on the same folder.
func TestEF21AC25APulledReleaseNeverServesAgainThroughADesiredStateOnTheWiredRoad(t *testing.T) {
	key := newSigningKey(t)
	serving := liveEnvelope(t, key, releaseB, 2)
	r := newRoadRigWith(t, nil, &egret.Held{DesiredToken: string(serving)})
	keepLive(t, r.dir, liveEnvelope(t, key, releaseA, 1))
	keepLive(t, r.dir, serving)
	pull := map[string]any{
		docEnvironment: stagingEnv, docRelease: releaseA, docServing: releaseB,
		docIssued: testNow().Format(time.RFC3339), docExpires: testNow().Add(4 * time.Minute).Format(time.RFC3339),
		docPolicy: r.first.Digest, docContract: "1",
	}
	got := r.call(t, http.MethodPut, "/_baori/v1/releases/"+releaseA+"/pull", dsse.BundleMediaType,
		signedRequest(dsse.PayloadTypePullRequest, pull, r.one))
	if got.status != http.StatusCreated {
		t.Fatalf("a person-signed pull answered %+v", got)
	}
	desiredPath := "/_baori/v1/environments/" + stagingEnv + "/desired"
	got = r.call(t, http.MethodPut, desiredPath, desiredType, desiredNaming(t, r.one, r.first, r.server, 5, releaseA))
	if got.status != http.StatusConflict || got.code != chain.CodeDesiredReleasePulled {
		t.Fatalf("a desired state naming the pulled release answered %+v", got)
	}
	again := &roadRig{
		wiredChain: wireChainWith(t, r.first, r.env, r.store), first: r.first, one: r.one, server: r.server,
	}
	got = again.call(t, http.MethodPut, desiredPath, desiredType,
		desiredNaming(t, r.one, r.first, r.server, 6, releaseA))
	if got.status != http.StatusConflict || got.code != chain.CodeDesiredReleasePulled {
		t.Fatalf("after a restart a desired state naming the pulled release answered %+v", got)
	}
}
