package compare

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/viewlink"
)

// bundleOf is a Sigstore bundle whose envelope carries the payload.
func bundleOf(payload []byte) []byte {
	envelope := mustJSON(map[string]any{
		"payload": base64.StdEncoding.EncodeToString(payload), "payloadType": "application/vnd.baori.release.v1+json",
		"signatures": []map[string]string{{"keyid": "k", "sig": base64.StdEncoding.EncodeToString([]byte("sig"))}},
	})
	return mustJSON(map[string]any{"mediaType": dsse.BundleMediaType, "dsseEnvelope": json.RawMessage(envelope)})
}

// keptAs writes a kept file under a name, holding a signed desired state and a release bundle as given.
func keptAs(t *testing.T, dir, name string, desired egret.DesiredState, bundle []byte) {
	t.Helper()
	signed := mustJSON(map[string]any{
		"payload": base64.StdEncoding.EncodeToString(mustJSON(desired)), "payloadType": "x", "signatures": []any{},
	})
	folder := filepath.Join(dir, keptFolder)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatalf("making the folder: %v", err)
	}
	if err := os.WriteFile(filepath.Join(folder, name), mustJSON(keptFile{Envelope: signed, ReleaseBundle: bundle}),
		0o600); err != nil {
		t.Fatalf("writing a kept file: %v", err)
	}
}

// @obligation AC-50
// TestAC50AKeptFileThatIsNotAGoodReleaseIsLeftOut proves the reader trusts nothing it cannot check: a name that is
// not a digest, a folder in a digest's place, a file that does not read, a bundle that is not a bundle, and a bundle
// whose payload is not the release the desired state names are each left out, and the good release stays.
func TestAC50AKeptFileThatIsNotAGoodReleaseIsLeftOut(t *testing.T) {
	dir := t.TempDir()
	good := keptRelease(t, dir, production, 1, releaseWith(agentOf("support", 100)), false)
	folder := filepath.Join(dir, keptFolder)
	hex := func(c string) string { return strings.Repeat(c, 64) + ".json" }
	if os.WriteFile(filepath.Join(folder, "notes.txt"), []byte("{}"), 0o600) != nil ||
		os.Mkdir(filepath.Join(folder, hex("a")), 0o700) != nil ||
		os.WriteFile(filepath.Join(folder, hex("b")), []byte("not json"), 0o600) != nil {
		t.Fatal("writing the bad files")
	}
	notBundle := []byte(`{"mediaType":"wrong"}`)
	keptAs(t, dir, hex("c"), egret.DesiredState{
		Environment: production, SigstoreBundleRef: egret.BundleRef{Digest: chain.DigestOf(notBundle)},
	}, notBundle)
	other := bundleOf(releaseWith(agentOf("billing", 1)))
	keptAs(t, dir, hex("d"), egret.DesiredState{
		Environment: production, ReleaseDigest: chain.DigestOf([]byte("another release")),
		SigstoreBundleRef: egret.BundleRef{Digest: chain.DigestOf(other)},
	}, other)
	got, err := DirReleases{Dir: dir}.List(context.Background(), production)
	if err != nil || len(got) != 1 || got[0].Digest != good {
		t.Fatalf("got %+v %v, want only the good release", got, err)
	}
}

// @obligation AC-50
// TestAC50AServingDigestTheRoadDoesNotHoldKeepsTheNewestFirstAndAFolderThatDoesNotOpenFails proves the serving digest
// moves only a release the road kept, and that a kept folder that cannot be read is an error, not an empty list.
func TestAC50AServingDigestTheRoadDoesNotHoldKeepsTheNewestFirstAndAFolderThatDoesNotOpenFails(t *testing.T) {
	dir := t.TempDir()
	keptRelease(t, dir, production, 1, releaseWith(agentOf("support", 100)), false)
	two := keptRelease(t, dir, production, 2, releaseWith(agentOf("support", 200)), false)
	for _, serving := range []string{"", "sha256:" + strings.Repeat("f", 64), two} {
		releases := DirReleases{Dir: dir, Serving: func(string) string { return serving }}
		got, err := releases.List(context.Background(), production)
		if err != nil || len(got) != 2 || got[0].Digest != two {
			t.Fatalf("serving %q: got %+v %v, want the newest first", serving, got, err)
		}
	}
	broken := t.TempDir()
	if os.WriteFile(filepath.Join(broken, keptFolder), []byte("a file"), 0o600) != nil {
		t.Fatal("writing the file")
	}
	if got, err := (DirReleases{Dir: broken}).List(context.Background(), production); err == nil {
		t.Fatalf("got %+v, want an error when the kept folder is a file", got)
	}
}

// @obligation AC-50
// TestAC50ModuleSuccessConnectionsAndNeverRulesAreFlowFacts proves the flow facts of an agent hold its module, what
// success looks like, each connection with its keys sorted and each never rule, and a change to one is a row.
func TestAC50ModuleSuccessConnectionsAndNeverRulesAreFlowFacts(t *testing.T) {
	full := func(success, never string) contract.ReleaseAgentDef {
		agent := agentOf("support", 200)
		module := contract.Name("mail")
		agent.Module = &module
		agent.Success = &contract.Sentence{Text: success}
		agent.Connections = []contract.ReleaseAgentDefConnectionsItem{{Name: "shop", Keys: []string{"token", "id"}}}
		agent.Never = []contract.Sentence{{Text: never}}
		return agent
	}
	facts := factsOf(full("Mail answered.", "Never refund."))
	if facts["module"] != "Module=mail" || facts["success"] != "What success looks like=Mail answered." ||
		facts["connections.shop"] != "Connection=id, token" {
		t.Fatalf("got %v, want the module, success and the sorted connection keys", facts)
	}
	flows, _ := rowsBetween(t, releaseWith(full("Mail answered.", "Never refund.")),
		releaseWith(full("Mail answered fast.", "Never refund.")))
	if len(flows) != 1 || flows[0].Name != "success" || flows[0].Change != Changed {
		t.Fatalf("got %+v, want only the success fact changed", flows)
	}
	flows, _ = rowsBetween(t, releaseWith(full("x", "Never refund.")), releaseWith(full("x", "Never email.")))
	if len(flows) != 2 || flows[0].Label != "Never rule" || flows[1].Label != "Never rule" {
		t.Fatalf("got %+v, want one never rule removed and one added", flows)
	}
}

// factsOf is the flow facts of one agent, by name, each as its label and value.
func factsOf(agent contract.ReleaseAgentDef) map[string]string {
	facts := map[string]string{}
	for _, f := range flowFacts(contract.Release{Projection: contract.ReleaseProjection{
		Agents: []contract.ReleaseAgentDef{agent},
	}}) {
		facts[f.name] = f.label + "=" + f.value
	}
	return facts
}

// failingReleases is a store whose reading fails for the named environment.
type failingReleases struct {
	memReleases
	failing string
}

func (f *failingReleases) List(ctx context.Context, environment string) ([]Release, error) {
	if environment == f.failing {
		return nil, errors.New("the store did not read")
	}
	return f.memReleases.List(ctx, environment)
}

// @obligation AC-50
// TestAC50AReleaseThatDoesNotReadOrAStoreThatFailsIsAFailedView proves a payload that does not read on either side,
// and a store that fails for either environment, fail the view instead of showing rows.
func TestAC50AReleaseThatDoesNotReadOrAStoreThatFailsIsAFailedView(t *testing.T) {
	good := Release{Payload: releaseWith(agentOf("support", 200))}
	bad := Release{Payload: []byte("not json")}
	for _, pair := range [][2]Release{{bad, good}, {good, bad}} {
		if _, _, err := (Options{}).rows(nil, pair[0], pair[1]); err == nil {
			t.Fatal("got rows, want an error for a payload that does not read")
		}
	}
	store := &failingReleases{memReleases: memReleases{by: map[string][]Release{}}}
	staging := "staging"
	store.live(production, 1, good.Payload)
	store.live(staging, 2, bad.Payload)
	link := viewlink.Link{ViewLink: contract.ViewLink{Purpose: "compare", Environment: staging}}
	answer := func() (any, error) {
		return Options{Releases: store}.answer(context.Background(), link, contract.TrustPolicy{})
	}
	if got, err := answer(); err == nil || got != nil {
		t.Fatalf("got %+v %v, want a failed view for a release that does not read", got, err)
	}
	for environment, state := range map[string]string{production: StateNoProduction, staging: StateNoOther} {
		store.failing = environment
		got, err := answer()
		if out, ok := got.(Answer); err == nil || !ok || out.State != state {
			t.Fatalf("store failing for %s: got %+v %v, want state %s and the error", environment, got, err, state)
		}
	}
}

// @obligation AC-50
// TestAC50ANegativeAmountKeepsItsSignBeforeTheWholePart proves a negative amount reads as a person writes it.
func TestAC50ANegativeAmountKeepsItsSignBeforeTheWholePart(t *testing.T) {
	for amount, want := range map[int64]string{-1250: "USD -12.50", -5: "USD -0.05"} {
		if got := moneyText(contract.Money{AmountMinor: amount, Currency: "USD"}); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
}
