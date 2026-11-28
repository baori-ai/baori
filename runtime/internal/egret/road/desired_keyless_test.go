package road

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse/keyless"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/gate"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// The keyless desired upload was recorded from baori release --ci to a connected server, through the fake Fulcio and
// Rekor of packages/baori/test/release-keyless.test.ts (BAORI_RECORD_DESIRED_UPLOAD): the desired state's DSSE
// envelope with its Sigstore bundle beside it. The fake root is the one those fakes certify under.
const (
	keylessUpload = "testdata/keyless-desired-upload.json"
	keylessRoot   = "../../dsse/keyless/testdata/fake-root.json"
	keylessDigest = "sha256:15c12ddb3cbe7cc77866d97eb351fcf220feab716a1a79c168fd484f968d0d31"
)

// keylessPolicies is a policy store whose policy in force is the first-policy fixture with the given CI identities
// and staging rules.
type keylessPolicies struct{ payload []byte }

func (p keylessPolicies) Current() (chain.Signed, bool, error) {
	return chain.Signed{Digest: keylessDigest, Payload: p.payload}, true, nil
}

func (keylessPolicies) Accepted(string) (chain.Signed, bool, error) {
	return chain.Signed{}, false, nil
}
func (keylessPolicies) Append(chain.Signed) error        { return nil }
func (keylessPolicies) History() ([]chain.Signed, error) { return nil, nil }

// ciPolicy is the first-policy fixture pinning the recorded GitHub workflow, or nothing, with staging's rules and
// daily runs.
func ciPolicy(t *testing.T, pinned bool, rules string, runs int64) keylessPolicies {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "packages", "contract", "conformance",
		"trust-policy", "pass", "first-policy.json"))
	if err != nil {
		t.Fatal(err)
	}
	var policy contract.TrustPolicy
	if err := json.Unmarshal(raw, &policy); err != nil {
		t.Fatal(err)
	}
	policy.CIIdentities = nil
	if pinned {
		claims := map[string]json.RawMessage{}
		for name, value := range map[string]string{
			"repository_id": "495574555", "repository_owner_id": "71096353",
			"job_workflow_ref": "acme/refund-helper/.github/workflows/release.yml@refs/heads/main",
		} {
			claims[name], _ = json.Marshal(value)
		}
		policy.CIIdentities = []contract.TrustPolicyCIIdentitiesItem{{
			Provider: "github", Issuer: "https://token.actions.githubusercontent.com", Signing: "keyless",
			Claims: claims, Scope: []string{chain.ScopeTest}, Label: "ci", AddedAt: "2026-11-01T00:00:00Z",
		}}
	}
	staging := policy.Environments[staging]
	staging.Rules, staging.MaxRunsPerDay = rules, runs
	policy.Environments["staging"] = staging
	payload, err := json.Marshal(policy)
	if err != nil {
		t.Fatal(err)
	}
	return keylessPolicies{payload: payload}
}

// fakeRoots is the root in force the road's keyless verifier reads: the recorded fake root.
type fakeRoots struct{ root *keyless.TrustedRoot }

func (f fakeRoots) CurrentRoot() *keyless.TrustedRoot { return f.root }

func (fakeRoots) InstallRoot([]byte) error { return nil }

// keylessRig is the real desired route with the real keyless verifier over the recorded fake root, on the clock the
// recording was made at; only the runner is a fake.
func keylessRig(t *testing.T, policy keylessPolicies, walls *gate.Walls) (DesiredOptions, *seams.FakeDesiredRunner) {
	t.Helper()
	raw, err := os.ReadFile(keylessRoot)
	if err != nil {
		t.Fatal(err)
	}
	root, err := keyless.LoadTrustedRoot(raw)
	if err != nil {
		t.Fatal(err)
	}
	at := func() time.Time { return time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC) }
	runner := &seams.FakeDesiredRunner{Outcome: seams.Outcome{Stage: seams.StageLive}}
	return DesiredOptions{
		Policies: policy, Runner: runner, Sequences: &Sequences{Dir: t.TempDir()}, Progress: &Progress{},
		Environment: staging, Now: at, Server: func() string { return thisServer }, Limiter: roomy(),
		Keyless: Keyless(fakeRoots{root: root}, at), Walls: walls,
	}, runner
}

// recordedUpload is the recorded keyless upload, with an edit made to its JSON.
func recordedUpload(t *testing.T, edit func(map[string]any)) []byte {
	t.Helper()
	raw, err := os.ReadFile(keylessUpload)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	edit(body)
	out, _ := json.Marshal(body)
	return out
}

func putDesired(t *testing.T, o DesiredOptions, body []byte) sent {
	t.Helper()
	return send(t, NewDesiredHandler(o), http.MethodPut, "/_baori/v1/environments/staging/desired", desiredType, body)
}

// @obligation AC-21 PI-05
// TestAC21AKeylessDesiredStateVerifiesAgainstThePinnedCIIdentity sends the recorded --ci upload through the real
// road: its Sigstore bundle verifies offline under the pinned GitHub workflow, the runner gets it as signed by CI.
func TestAC21AKeylessDesiredStateVerifiesAgainstThePinnedCIIdentity(t *testing.T) {
	o, runner := keylessRig(t, ciPolicy(t, true, chain.ScopeTest, 1000), nil)
	putDesired(t, o, recordedUpload(t, func(map[string]any) {})).is(t, http.StatusCreated, "")
	runs := runner.Runs()
	if len(runs) != 1 || runs[0].Signed.Kind != seams.SignerCI || runs[0].Signed.PolicyDigest != keylessDigest {
		t.Fatalf("the runner got %+v, want one upload signed by CI", runs)
	}
}

// @obligation AC-22 PI-05
// TestAC22AKeylessDesiredStateFailsClosedWithAStableCode refuses, before anything runs: no pinned CI identity
// (desired-ci-identity-missing), no keyless verifier, a desired state whose payload is not the bundle's, a bundle
// for a strict environment, and a bundle that is not one (desired-keyless-unverified).
func TestAC22AKeylessDesiredStateFailsClosedWithAStableCode(t *testing.T) {
	swapped := func(body map[string]any) {
		desired, _ := body["desired"].(map[string]any)
		desired["payload"] = base64.StdEncoding.EncodeToString([]byte(`{"environment":"staging"}`))
	}
	broken := func(body map[string]any) { body["desired_bundle"] = base64.StdEncoding.EncodeToString([]byte("{}")) }
	cases := []struct {
		name   string
		policy keylessPolicies
		edit   func(map[string]any)
		noKey  bool
		code   string
	}{
		{
			"no pinned identity", ciPolicy(t, false, chain.ScopeTest, 1000), func(map[string]any) {}, false,
			CodeDesiredCIIdentityMissing,
		},
		{
			"no verifier", ciPolicy(t, true, chain.ScopeTest, 1000), func(map[string]any) {}, true,
			CodeDesiredCIIdentityMissing,
		},
		{"payload swapped", ciPolicy(t, true, chain.ScopeTest, 1000), swapped, false, CodeDesiredKeylessUnverified},
		{
			"strict environment", ciPolicy(t, true, chain.ScopeStrict, 1000), func(map[string]any) {}, false,
			CodeDesiredKeylessUnverified,
		},
		{"not a bundle", ciPolicy(t, true, chain.ScopeTest, 1000), broken, false, CodeDesiredKeylessUnverified},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			o, runner := keylessRig(t, c.policy, nil)
			if c.noKey {
				o.Keyless = nil
			}
			got := putDesired(t, o, recordedUpload(t, c.edit))
			got.is(t, http.StatusForbidden, c.code)
			if len(runner.Runs()) != 0 || got.body["sentence"] == "" {
				t.Fatalf("a refused keyless desired state ran, or said no next step: %v", got.body)
			}
		})
	}
}

// @obligation AC-68 PI-14
// TestAC68TheRoadRefusesAnEnvironmentOverItsDailyQuota runs the walls the connector mounts on the desired route: a
// staging limited to one run a day takes the first upload and refuses the next with environment-over-quota and a
// sentence naming staging.
func TestAC68TheRoadRefusesAnEnvironmentOverItsDailyQuota(t *testing.T) {
	walls := &gate.Walls{Now: func() time.Time { return time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC) }}
	policy := ciPolicy(t, true, chain.ScopeTest, 1)
	first, _ := keylessRig(t, policy, walls)
	putDesired(t, first, recordedUpload(t, func(map[string]any) {})).is(t, http.StatusCreated, "")
	again, runner := keylessRig(t, policy, walls)
	got := putDesired(t, again, recordedUpload(t, func(map[string]any) {}))
	got.is(t, http.StatusTooManyRequests, gate.CodeEnvironmentOverQuota)
	if sentence, _ := got.body["sentence"].(string); len(runner.Runs()) != 0 || sentence == "" {
		t.Fatalf("an upload over the quota ran, or said nothing: %v", got.body)
	}
}
