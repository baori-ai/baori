package chain

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

// schemaDir holds the runtime's byte copies of the contract schemas.
const schemaDir = "../../contract/schemas/writer"

// frozenServerCodes is the server code list of the frozen spec, in its order.
func frozenServerCodes() []string {
	return strings.Fields(`
		policy-signer-outside policy-signatures-short policy-sequence-skipped policy-previous-mismatch
		policy-expiry-too-long policy-key-removed policy-widening-one-signature policy-strict-without-presence
		policy-presence-keys-short policy-ci-name-only policy-ci-not-staging policy-test-key-change
		policy-remove-needs-two policy-webmail-domain policy-person-unbound policy-break-glass-chain
		policy-calls-duplicate policy-calls-unknown-environment policy-runs-over-limit
		policy-unknown policy-sequence-mismatch
		release-digest-mismatch release-policy-unknown release-outside-policy release-wrong-environment
		release-test-key-scope release-road release-sequence-older release-projection-differs release-image-not-target
		approval-signer-outside approval-binding approval-replayed approval-expired production-no-cosignature
		production-presence-keys-short production-break-glass-hold production-two-person production-author-unmatched
		production-policy-expired
		builder-sandbox-missing builder-busy builder-timeout builder-quota builder-host-refused builder-env-read
		builder-secret-read builder-disk-low builder-scratch-full builder-failed builder-host-reachable
		state-not-writable
		desired-outside-policy desired-other-environment desired-other-server desired-old-sequence root-lower-serial
		root-expired
		root-not-chained people-not-in-policy rollback-not-approved rollback-not-person rollback-old-sequence
		rollback-stale rollback-policy-changed plan-limit-environments key-paused-removal golive-no-passkey
		golive-not-waiting widening-not-waiting passkey-not-registered passkey-challenge-spent passkey-refused
		passkey-enrol-code view-link-used view-link-expired view-link-in-query view-person-not-in-policy view-link-bad
		c9-field-refused statement-key-only statement-old statement-expired`)
}

// @obligation AC-36
// TestServerCodesEqualTheFrozenList proves the Go server code list equals the frozen list, the first nineteen are the
// C10 chain codes (with the three policy rule codes), and every server and route code has its own sentence that says
// the fix with no em dash.
func TestServerCodesEqualTheFrozenList(t *testing.T) {
	if got, want := ServerCodes(), frozenServerCodes(); !slices.Equal(got, want) {
		t.Fatalf("got server codes %v, want %v", got, want)
	}
	if got, want := PolicyChainCodes(), frozenServerCodes()[:19]; !slices.Equal(got, want) {
		t.Fatalf("got chain codes %v, want %v", got, want)
	}
	all := slices.Concat(ServerCodes(), routeCodes(PolicyRoute()), routeCodes(SourceRoute()))
	if got, want := len(sentences()), len(slices.Compact(slices.Sorted(slices.Values(all)))); got != want {
		t.Fatalf("got %d sentences, want one per code, %d", got, want)
	}
	for _, code := range all {
		sentence := Sentence(code)
		if !strings.HasSuffix(sentence, ".") || strings.Contains(sentence, "\u2014") || strings.Contains(sentence, code) {
			t.Errorf("got %q for %s, want a sentence of its own that ends with a period", sentence, code)
		}
	}
}

// TestFrozenSentencesAreKept proves the two sentences the spec freezes are written as frozen, and an unknown code gets
// a sentence that names it.
func TestFrozenSentencesAreKept(t *testing.T) {
	if got := Sentence(CodePolicyUnknown); got !=
		"Send the trust policy straight to this server with baori policy:send, then sync again." {
		t.Errorf("got %q for policy-unknown, want the frozen sentence", got)
	}
	if got := Sentence("builder-sandbox-missing"); !strings.Contains(got,
		"elease with baori release --image until the sandbox runtime is installed") {
		t.Errorf("got %q for builder-sandbox-missing, want the frozen sentence", got)
	}
	if got := Sentence("not-a-code"); !strings.Contains(got, "not-a-code") {
		t.Errorf("got %q for an unknown code, want a sentence that names it", got)
	}
}

func routeCodes(route Route) []string {
	var codes []string
	for _, status := range slices.Sorted(maps.Keys(route.Codes)) {
		codes = append(codes, route.Codes[status]...)
	}
	return codes
}

type openAPI struct {
	Paths map[string]map[string]openAPIOperation `json:"paths"`
}

// openAPIOperation is one method of a path.
type openAPIOperation struct {
	Parameters []struct {
		Name string `json:"name"`
		In   string `json:"in"`
	} `json:"parameters"`
	RequestBody struct {
		MaxBody int64 `json:"x-baori-max-body-bytes"`
	} `json:"requestBody"`
	Responses map[string]struct {
		Refusals []string `json:"x-baori-refusals"`
	} `json:"responses"`
}

// schemaRoute reads a route schema into the Route it describes.
func schemaRoute(t *testing.T, name string) Route {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(schemaDir, name)) //nolint:gosec // a fixed schema directory of this repository
	if err != nil {
		t.Fatalf("reading %s: %v", name, err)
	}
	var doc openAPI
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("reading %s: %v", name, err)
	}
	if len(doc.Paths) != 1 {
		t.Fatalf("got %d paths in %s, want one", len(doc.Paths), name)
	}
	var route Route
	for path, methods := range doc.Paths {
		put, ok := methods["put"]
		if !ok {
			t.Fatalf("got %s without a PUT, want it", name)
		}
		route = Route{Pattern: "PUT " + path, MaxBody: put.RequestBody.MaxBody, Codes: map[int][]string{}}
		for _, parameter := range put.Parameters {
			if parameter.In == "path" {
				route.Param = parameter.Name
			}
		}
		for status, answer := range put.Responses {
			code, _ := strconv.Atoi(status)
			route.Codes[code] = answer.Refusals
		}
		maps.DeleteFunc(route.Codes, func(_ int, codes []string) bool { return len(codes) == 0 })
	}
	return route
}

// @obligation AC-36
// TestRouteCodesEqualTheSchemas proves each /_baori/v1 route's pattern, path value, body limit and refusal codes by
// status equal its schema's path, parameter, x-baori-max-body-bytes and x-baori-refusals.
func TestRouteCodesEqualTheSchemas(t *testing.T) {
	cases := map[string]Route{"policy-upload.json": PolicyRoute(), "source-upload.json": SourceRoute()}
	for name, route := range cases {
		t.Run(name, func(t *testing.T) {
			want := schemaRoute(t, name)
			if route.Pattern != want.Pattern || route.Param != want.Param || route.MaxBody != want.MaxBody {
				t.Fatalf("got %s %s %d, want %s %s %d", route.Pattern, route.Param, route.MaxBody, want.Pattern,
					want.Param, want.MaxBody)
			}
			if !maps.EqualFunc(route.Codes, want.Codes, slices.Equal[[]string]) {
				t.Fatalf("got codes %v, want %v", route.Codes, want.Codes)
			}
		})
	}
}

// TestChainCodesHaveAClassAndAnError proves each chain code family has its observed-state class, Refuse gives an
// egret refusal carrying the code, and the passing codes are the ones a later step on the server lifts.
func TestChainCodesHaveAClassAndAnError(t *testing.T) {
	families := map[string]string{
		"policy": ClassPolicy, "release": ClassRelease, "builder": ClassRelease, "approval": ClassApproval,
		"production": ClassApproval,
	}
	for _, code := range ServerCodes() {
		family, _, _ := strings.Cut(code, "-")
		want, wantOK := families[family]
		if class, ok := ClassOf(code); class != want || ok != wantOK {
			t.Errorf("got class %q for %s, want %q", class, code, want)
		}
		var refusal egret.Refusal
		if err := Refuse(code); !errors.As(err, &refusal) || refusal.Code != code {
			t.Errorf("got %v for %s, want an egret refusal with the code", err, code)
		}
	}
}

// TestPassingCodesAreTriedAgain proves the passing codes are the ones a later step on the server lifts, and DigestOf
// writes the contract's digest.
func TestPassingCodesAreTriedAgain(t *testing.T) {
	for _, code := range []string{CodePolicyUnknown, "release-policy-unknown", "builder-busy", CodeStateNotWritable} {
		if !Passing(code) {
			t.Errorf("got %s lasting, want it passing", code)
		}
	}
	if Passing("release-outside-policy") || !IsChainCode("policy-key-removed") || IsChainCode(CodePolicyUnknown) {
		t.Errorf("got a lasting code passing or the chain list wrong")
	}
	if got := DigestOf([]byte("test")); got != "sha256:9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08" {
		t.Errorf("got %s, want the sha256 of the bytes", got)
	}
}
