package compare

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/settings"
)

// madeUp is a setting key the table does not declare.
const madeUp = "made.up.key"

// agentOf is a release agent with a per-run budget in cents and the named tools.
func agentOf(name string, perRunMinor int64, tools ...string) contract.ReleaseAgentDef {
	agent := contract.ReleaseAgentDef{
		Name: contract.Name(name), Job: contract.Sentence{By: "01J0000000000000000000000A", Text: "Answer support mail."},
		Budget: contract.ReleaseAgentDefBudget{PerRun: contract.Money{AmountMinor: perRunMinor, Currency: "USD"}},
		Steps:  3, Hosts: []string{"api.shopify.com"}, DataClasses: []string{"internal"},
	}
	for _, tool := range tools {
		agent.Tools = append(agent.Tools, contract.ReleaseAgentDefToolsItem{Name: tool, Access: "read"})
	}
	return agent
}

// releaseWith is the payload bytes of a release holding the agents.
func releaseWith(agents ...contract.ReleaseAgentDef) []byte {
	raw, _ := json.Marshal(contract.Release{DocType: "release", Projection: contract.ReleaseProjection{Agents: agents}})
	return raw
}

// rowsBetween compares two release payloads with the real settings reader.
func rowsBetween(t *testing.T, base, next []byte) (flows, settingRows []Row) {
	t.Helper()
	flows, settingRows, err := Options{}.rows(settings.CodeSettingsOf, Release{Payload: base}, Release{Payload: next})
	if err != nil {
		t.Fatalf("comparing: %v", err)
	}
	return flows, settingRows
}

// @obligation AC-50
// TestAC50DifferencesAreExactAndEachRowSaysItsChangeInWords proves flows and settings differ exactly: a changed
// budget is changed, a new tool is added, a dropped tool is removed, an equal fact is no row, and each row carries its
// change in words with the two values.
func TestAC50DifferencesAreExactAndEachRowSaysItsChangeInWords(t *testing.T) {
	base := releaseWith(agentOf("support", 200, "refund", "lookup"))
	next := releaseWith(agentOf("support", 500, "lookup", "email"))
	flows, settingRows := rowsBetween(t, base, next)
	got := map[string]Row{}
	for _, row := range flows {
		got[row.Name] = row
	}
	added, removed := got["tools.email"], got["tools.refund"]
	if len(flows) != 2 || added.Change != Added || added.ChangeWord != "Added" || added.Base != absent {
		t.Fatalf("got flows %+v, want email added and nothing else new", flows)
	}
	if removed.Change != Removed || removed.ChangeWord != "Removed" || removed.Next != absent {
		t.Fatalf("got flows %+v, want refund removed", flows)
	}
	checkBudgetChanged(t, settingRows)
	flows, settingRows = rowsBetween(t, base, base)
	if len(flows)+len(settingRows) != 0 {
		t.Fatalf("got %+v %+v, want no rows for the same release", flows, settingRows)
	}
}

// checkBudgetChanged fails unless the only setting row is the per-run budget changed from USD 2.00 to USD 5.00.
func checkBudgetChanged(t *testing.T, settingRows []Row) {
	t.Helper()
	if len(settingRows) != 1 || settingRows[0].Name != settings.KeyBudgetRun || settingRows[0].Change != Changed ||
		settingRows[0].ChangeWord != "Changed" || settingRows[0].Base != "USD 2.00" ||
		settingRows[0].Next != "USD 5.00" || settingRows[0].Agent != "support" {
		t.Fatalf("got settings %+v, want the per-run budget changed from USD 2.00 to USD 5.00", settingRows)
	}
}

// @obligation AC-50
// TestAC50AnAgentOnlyInOneReleaseIsAddedOrRemovedWholeAndNoLineOfCodeIsShown proves a new agent's facts are all added,
// and that a row holds only the fields of a fact, never a code line.
func TestAC50AnAgentOnlyInOneReleaseIsAddedOrRemovedWholeAndNoLineOfCodeIsShown(t *testing.T) {
	flows, settingRows := rowsBetween(t, releaseWith(agentOf("support", 200)),
		releaseWith(agentOf("support", 200), agentOf("billing", 100)))
	for _, row := range append(flows, settingRows...) {
		if row.Agent != "billing" || row.Change != Added {
			t.Fatalf("got %+v, want only the billing agent's facts, all added", row)
		}
	}
	if len(flows) < 4 || len(settingRows) < 1 {
		t.Fatalf("got %d flows and %d settings, want every fact of the new agent", len(flows), len(settingRows))
	}
	raw, _ := json.Marshal(flows)
	var fields map[string]any
	var list []map[string]any
	if json.Unmarshal(raw, &list) != nil || len(list) == 0 {
		t.Fatalf("got %s, want rows", raw)
	}
	fields = list[0]
	for field := range fields {
		switch field {
		case "agent", "name", "label", "change", "change_word", "base", "next", "waiting":
		default:
			t.Fatalf("got field %s, want fact fields only", field)
		}
	}
}

// @obligation AC-54
// TestAC54EverySettingOfTheTableHasAPlainLabelAndAnUnknownOneShowsItsExactName proves a setting with no label fails
// this test, the label is the table's name and the exact name is the key, an unknown setting falls back to its exact
// name, and a setting the table still marks waiting is flagged.
func TestAC54EverySettingOfTheTableHasAPlainLabelAndAnUnknownOneShowsItsExactName(t *testing.T) {
	waitingSeen := false
	for _, row := range settings.Table() {
		if strings.TrimSpace(row.Name) == "" {
			t.Fatalf("got setting %s with no label, want a plain label for every setting", row.Key)
		}
		if Label(row.Key) != row.Name {
			t.Fatalf("got label %q for %s, want %q", Label(row.Key), row.Key, row.Name)
		}
		waitingSeen = waitingSeen || (row.Status == "waiting" && waiting(row.Key))
	}
	if !waitingSeen {
		t.Fatal("got no waiting setting flagged, want the table's waiting rows flagged")
	}
	if got := Label(madeUp); got != madeUp {
		t.Fatalf("got %q, want the exact name for a setting the table does not declare", got)
	}
}

// @obligation AC-54
// TestAC54ARowShowsItsLabelThenItsExactNameAndFlagsAWaitingSetting proves the answer carries the plain label and the
// exact name apart, so the page shows the label first and the name smaller below, and a setting marked waiting is
// flagged on its row, with a fallback to the exact name for an unknown key.
func TestAC54ARowShowsItsLabelThenItsExactNameAndFlagsAWaitingSetting(t *testing.T) {
	read := func(_ []byte, _ string) (contract.CodeSettings, *settings.Refusal) {
		target := "review"
		return contract.CodeSettings{Settings: []contract.SettingValue{
			{Key: "budget.park.wait", Type: "duration", Value: json.RawMessage(`"2h"`)},
			{Key: "approval.count", Target: &target, Type: "integer", Value: json.RawMessage(`2`)},
			{Key: madeUp, Type: "label", Value: json.RawMessage(`"x"`)},
		}}, nil
	}
	rows := diff(nil, settingFacts(read, nil, "support"))
	by := map[string]Row{}
	for _, row := range rows {
		by[row.Name] = row
	}
	if r := by["budget.park.wait"]; r.Label != "Parked run waits" || !r.Waiting || r.Next != "2h" {
		t.Fatalf("got %+v, want the plain label, the exact name and the waiting flag", r)
	}
	if r := by["approval.count[review]"]; r.Label != "Approvers needed for review" || r.Waiting || r.Next != "2" {
		t.Fatalf("got %+v, want the label with its target", r)
	}
	if r := by[madeUp]; r.Label != madeUp {
		t.Fatalf("got %+v, want the exact name as the label", r)
	}
}

// @obligation AC-50
// TestAC50MoneyAndSwitchValuesReadAsPeopleReadThem proves amounts are written in the currency's own minor unit and a
// switch as on or off.
func TestAC50MoneyAndSwitchValuesReadAsPeopleReadThem(t *testing.T) {
	money := func(amount int64, currency string) string {
		return valueText(contract.SettingValue{Value: json.RawMessage(
			`{"amount_minor":` + string(mustJSON(amount)) + `,"currency":"` + currency + `"}`)})
	}
	for got, want := range map[string]string{
		money(5, "USD"): "USD 0.05", money(1250, "EUR"): "EUR 12.50", money(500, "JPY"): "JPY 500",
		money(1500, "KWD"): "KWD 1.500", money(0, "USD"): "USD 0.00",
		valueText(contract.SettingValue{Value: json.RawMessage(`true`)}):         "on",
		valueText(contract.SettingValue{Value: json.RawMessage(`false`)}):        "off",
		valueText(contract.SettingValue{Value: json.RawMessage(`["b","a"]`)}):    "a, b",
		valueText(contract.SettingValue{Value: json.RawMessage(`10000000`)}):     "10000000",
		valueText(contract.SettingValue{Value: json.RawMessage(`"label text"`)}): "label text",
	} {
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
}

func mustJSON(v any) []byte {
	raw, _ := json.Marshal(v)
	return raw
}

// keptRelease writes one kept file the way the apply pipeline does, for a release payload and environment.
func keptRelease(t *testing.T, dir, environment string, sequence int64, payload []byte, tamper bool) string {
	t.Helper()
	envelope := mustJSON(map[string]any{
		"payload": base64.StdEncoding.EncodeToString(payload), "payloadType": "application/vnd.baori.release.v1+json",
		"signatures": []map[string]string{{"keyid": "k", "sig": base64.StdEncoding.EncodeToString([]byte("sig"))}},
	})
	bundle := mustJSON(map[string]any{"mediaType": dsse.BundleMediaType, "dsseEnvelope": json.RawMessage(envelope)})
	digest := chain.DigestOf(payload)
	desired := egret.DesiredState{
		Environment: environment, ReleaseDigest: digest, SigstoreBundleRef: egret.BundleRef{Digest: chain.DigestOf(bundle)},
	}
	desired.Sequence = sequence
	signed := mustJSON(map[string]any{
		"payload": base64.StdEncoding.EncodeToString(mustJSON(desired)), "payloadType": "x", "signatures": []any{},
	})
	if tamper {
		bundle = append(bundle[:len(bundle)-1:len(bundle)-1], ' ', '}')
	}
	folder := filepath.Join(dir, keptFolder)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatalf("making the folder: %v", err)
	}
	file := mustJSON(keptFile{Envelope: signed, ReleaseBundle: bundle})
	name := strings.TrimPrefix(digest, "sha256:") + ".json"
	if err := os.WriteFile(filepath.Join(folder, name), file, 0o600); err != nil {
		t.Fatalf("writing a kept file: %v", err)
	}
	return digest
}

// @obligation AC-50
// TestAC50TheComparisonReadsTheReleasesTheRoadKeptAndSkipsOneThatNoLongerMatchesItsDigest proves DirReleases reads the
// apply pipeline's kept folder: per environment, newest first, the serving one first when the server says which, and a
// file whose bundle was changed on disk is left out.
func TestAC50TheComparisonReadsTheReleasesTheRoadKeptAndSkipsOneThatNoLongerMatchesItsDigest(t *testing.T) {
	dir := t.TempDir()
	one := keptRelease(t, dir, "production", 1, releaseWith(agentOf("support", 100)), false)
	two := keptRelease(t, dir, "production", 2, releaseWith(agentOf("support", 200)), false)
	keptRelease(t, dir, "production", 3, releaseWith(agentOf("support", 300)), true)
	keptRelease(t, dir, "staging", 4, releaseWith(agentOf("support", 400)), false)
	releases := DirReleases{Dir: dir}
	got, err := releases.List(context.Background(), "production")
	if err != nil || len(got) != 2 || got[0].Digest != two || got[1].Digest != one || got[0].Sequence != 2 {
		t.Fatalf("got %+v %v, want production's two good releases, newest first", got, err)
	}
	releases.Serving = func(string) string { return one }
	got, _ = releases.List(context.Background(), "production")
	if got[0].Digest != one {
		t.Fatalf("got %s first, want the serving release first", got[0].Digest)
	}
	none, err := DirReleases{Dir: t.TempDir()}.List(context.Background(), "production")
	if err != nil || len(none) != 0 {
		t.Fatalf("got %+v %v, want none for a folder with no kept releases", none, err)
	}
}
