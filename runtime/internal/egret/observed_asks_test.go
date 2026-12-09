package egret_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/asks"
)

// asksSamples is packages/contract/conformance/samples, where W0-contract writes the Egret asks samples.
const asksSamples = "../../../packages/contract/conformance/samples/"

// approvalsKey is the observed-state key of the approvals list, and financeLead an approver role code.
const (
	approvalsKey = "approvals"
	financeLead  = "finance-lead"
)

// asksFields are the observed-state keys of the Egret asks blocks, as a report mirrors them.
func asksFields() []string {
	return []string{"refused_releases", approvalsKey, "audit_confirmation", "asleep_at", "settings_schema_version"}
}

const asksDigest = "sha256:9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"

func asksSample(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(asksSamples, name)) //nolint:gosec // a fixed directory of this repository
	if err != nil {
		t.Fatalf("reading the sample %s: %v", name, err)
	}
	return data
}

func asksValue(t *testing.T, raw []byte) any {
	t.Helper()
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("decoding %s: %v", raw, err)
	}
	return decoded
}

func asksMarshal(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// asksState is a well-formed observed state carrying every Egret asks block.
func asksState() egret.ObservedState {
	return egret.ObservedState{
		Environment: "env-1", Release: "r-1", Health: egret.HealthOK, At: 10, LastSeen: 10,
		TrustPolicy: &egret.PolicySummary{Digest: asksDigest, Sequence: 3, ExpiresAt: 1795000000},
		RefusedReleases: []egret.RefusedRelease{
			{Release: asksDigest, Environment: "production", Code: "location-role-missing", At: 1794999990},
		},
		Approvals: []egret.ApprovalDetail{
			{Agent: "refunds", Risk: "high", AskedRoles: []string{financeLead}, DueAt: 1795000100, Status: "pending"},
		},
		AuditConfirmation: &egret.AuditConfirmation{
			ContractVersion: egret.AuditBatchVersion, Company: "01m89htrxp29v1q0swgp814fr5", LastSequence: 7,
			LastHash: strings.Repeat("ab", 32), Signature: "c2lnbmVk_-",
		},
		AsleepAt: 1795000200, SettingsSchemaVersion: 3,
	}
}

// @obligation AC-38
// TestAC38TheAsksSampleRoundTripsWithItsFieldNames proves the Go types read the W0-contract observed-state asks sample
// with no field left unknown and write it back to the same JSON, field name for field name.
func TestAC38TheAsksSampleRoundTripsWithItsFieldNames(t *testing.T) {
	sample := asksSample(t, "observed-state-egret-asks.json")
	read, err := egret.ReadObserved(sample)
	if err != nil {
		t.Fatalf("got %v reading the asks sample, want it read", err)
	}
	if len(read.RefusedReleases) == 0 || len(read.Approvals) == 0 || read.AuditConfirmation == nil {
		t.Fatalf("got %+v, want the sample's refused releases, approvals and audit confirmation", read)
	}
	got, _ := asksValue(t, asksMarshal(t, read)).(map[string]any)
	want, _ := asksValue(t, sample).(map[string]any)
	for _, field := range append([]string{"trust_policy"}, asksFields()...) {
		if want[field] == nil || !reflect.DeepEqual(got[field], want[field]) {
			t.Fatalf("got %s %v written back, want the sample's %v", field, got[field], want[field])
		}
	}
}

// @obligation AC-38
// TestAC38TheAuditReplySampleReadsAndWritesBack proves a sync reply carrying Egret's audit batch reads, holds the
// batch as its exact JSON object and writes it back unchanged.
func TestAC38TheAuditReplySampleReadsAndWritesBack(t *testing.T) {
	sample := asksSample(t, "sync-reply-audit.json")
	var reply egret.Reply
	if err := json.Unmarshal(sample, &reply); err != nil {
		t.Fatalf("got %v reading the audit reply sample, want it read", err)
	}
	if len(reply.Audit) == 0 || reply.Audit[0] != '{' {
		t.Fatalf("got audit %s, want the batch object", reply.Audit)
	}
	if got, want := asksValue(t, asksMarshal(t, reply)), asksValue(t, sample); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v written back, want the sample %v", got, want)
	}
}

// @obligation AC-38
// TestAC38AnApprovalNamingAPersonIsRefused proves the fail sample, an approval asking a person rather than a role, is
// refused, and so is every asked role that is not a role code.
func TestAC38AnApprovalNamingAPersonIsRefused(t *testing.T) {
	if _, err := egret.ReadObserved(asksSample(t, "fail/observed-state-approval-naming-a-person.json")); err == nil {
		t.Fatalf("got the approval naming a person read, want it refused")
	}
	for _, roles := range [][]string{
		{"alice@example.com"}, {"Alice"}, {"finance lead"}, {financeLead, financeLead}, {strings.Repeat("a", 65)},
	} {
		state := asksState()
		state.Approvals[0].AskedRoles = roles
		if state.Valid() == nil {
			t.Fatalf("got asked roles %q accepted, want them refused", roles)
		}
	}
}

// @obligation AC-38
// TestAC38ListsPastTheirMaxAreRefused proves the refused releases, the approvals and one approval's roles are taken up
// to their max and refused one past it.
func TestAC38ListsPastTheirMaxAreRefused(t *testing.T) {
	cases := map[string]func(*egret.ObservedState, int){
		"refused releases": func(o *egret.ObservedState, n int) {
			o.RefusedReleases = slices.Repeat(o.RefusedReleases[:1], n)
		},
		approvalsKey: func(o *egret.ObservedState, n int) { o.Approvals = slices.Repeat(o.Approvals[:1], n) },
		"asked roles": func(o *egret.ObservedState, n int) {
			o.Approvals[0].AskedRoles = nil
			for i := range n {
				o.Approvals[0].AskedRoles = append(o.Approvals[0].AskedRoles, "role-"+string(rune('a'+i)))
			}
		},
	}
	limits := map[string]int{
		"refused releases": asks.MaxRefusedReleases, approvalsKey: asks.MaxApprovalDetails, "asked roles": 16,
	}
	for name, fill := range cases {
		at, past := asksState(), asksState()
		fill(&at, limits[name])
		fill(&past, limits[name]+1)
		if err := at.Valid(); err != nil {
			t.Fatalf("got %v for %d %s, want the max taken", err, limits[name], name)
		}
		if past.Valid() == nil {
			t.Fatalf("got %d %s accepted, want one past the max refused", limits[name]+1, name)
		}
	}
}

// @obligation AC-38
// TestAC38AskBlocksOutOfShapeAreRefused proves Valid refuses each asks block out of its shape and takes each audit
// confirmation shape the contract allows.
//
//nolint:funlen // one table of shapes, read top to bottom
func TestAC38AskBlocksOutOfShapeAreRefused(t *testing.T) {
	if err := asksState().Valid(); err != nil {
		t.Fatalf("got %v for a well-formed asks state, want it valid", err)
	}
	refused := egret.AuditConfirmation{
		ContractVersion: egret.AuditBatchVersion, Company: "01M89HTRXP29V1Q0SWGP814FR5",
		Refused: "audit-chain-broken",
	}
	cases := map[string]func(*egret.ObservedState){
		"a release that is no digest":      func(o *egret.ObservedState) { o.RefusedReleases[0].Release = "r-1" },
		"an environment that is no name":   func(o *egret.ObservedState) { o.RefusedReleases[0].Environment = "Prod" },
		"a refusal code that is text":      func(o *egret.ObservedState) { o.RefusedReleases[0].Code = "it broke" },
		"a refusal before the epoch":       func(o *egret.ObservedState) { o.RefusedReleases[0].At = -1 },
		"an agent that is no name":         func(o *egret.ObservedState) { o.Approvals[0].Agent = "Refunds Bot" },
		"a risk off the closed set":        func(o *egret.ObservedState) { o.Approvals[0].Risk = "extreme" },
		"a status off the closed set":      func(o *egret.ObservedState) { o.Approvals[0].Status = "maybe" },
		"a due time before the epoch":      func(o *egret.ObservedState) { o.Approvals[0].DueAt = -1 },
		"a policy expiry before the epoch": func(o *egret.ObservedState) { o.TrustPolicy.ExpiresAt = -1 },
		"a sleep notice before the epoch":  func(o *egret.ObservedState) { o.AsleepAt = -1 },
		"a negative settings version":      func(o *egret.ObservedState) { o.SettingsSchemaVersion = -1 },
		"another audit contract":           func(o *egret.ObservedState) { o.AuditConfirmation.ContractVersion = "v2" },
		"an audit company that is no ULID": func(o *egret.ObservedState) { o.AuditConfirmation.Company = "acme" },
		"an audit sequence of 0":           func(o *egret.ObservedState) { o.AuditConfirmation.LastSequence = 0 },
		"an audit hash Egret never writes": func(o *egret.ObservedState) { o.AuditConfirmation.LastHash = asksDigest },
		"an audit signature that is text":  func(o *egret.ObservedState) { o.AuditConfirmation.Signature = "a b" },
		"an unknown audit refusal":         func(o *egret.ObservedState) { o.AuditConfirmation.Refused = "audit-other" },
		"a refusal with a sequence": func(o *egret.ObservedState) {
			with := refused
			with.LastSequence = 1
			o.AuditConfirmation = &with
		},
	}
	for name, change := range cases {
		state := asksState()
		change(&state)
		if state.Valid() == nil {
			t.Fatalf("got %s accepted, want it refused", name)
		}
	}
	state := asksState()
	state.AuditConfirmation = &refused
	if err := state.Valid(); err != nil {
		t.Fatalf("got %v for a known audit refusal, want it valid", err)
	}
}

// @obligation AC-38
// TestAC38NoAsksLeaveTheFieldsOut proves a state with no refused releases, approvals, audit confirmation, sleep
// notice, settings version or policy expiry leaves each field out, and an approval with no roles writes an empty list.
func TestAC38NoAsksLeaveTheFieldsOut(t *testing.T) {
	quiet := string(asksMarshal(t, egret.ObservedState{})) +
		string(asksMarshal(t, egret.PolicySummary{Digest: asksDigest, Sequence: 1}))
	for _, field := range asksFields() {
		if strings.Contains(string(quiet), `"`+field+`"`) {
			t.Fatalf("got %s, want %s left out", quiet, field)
		}
	}
	if policy := asksMarshal(t, egret.PolicySummary{}); strings.Contains(string(policy), "expires_at") {
		t.Fatalf("got %s, want a policy with no expiry to leave expires_at out", policy)
	}
	if got := asksMarshal(t, egret.ApprovalDetail{}); !strings.Contains(string(got), `"asked_roles":[]`) {
		t.Fatalf("got %s, want asked_roles written as an empty list", got)
	}
}

// @obligation AC-38
// TestAC38AnAuditBatchIsBoundedLikeLicences proves a reply's audit batch reads up to MaxAuditEvents events, as Egret's
// AuditBatch writes it, and a batch past it, or one that is not an object, does not read.
func TestAC38AnAuditBatchIsBoundedLikeLicences(t *testing.T) {
	batch := func(events int) string {
		return `{"interval_seconds":60,"fast":false,"reconcile":false,"dropped":false,"contract_version":"1",` +
			`"audit":{"contract_version":"egret.audit.batch.v1","answer":"events","company":"01m89htrxp29v1q0swgp814fr5",` +
			`"first_sequence":1,"last_sequence":1,"settings_version":3,"events":[` +
			strings.TrimSuffix(strings.Repeat(`{"sequence":1},`, events), ",") + `]}}`
	}
	var reply egret.Reply
	if err := json.Unmarshal([]byte(batch(asks.MaxAuditEvents)), &reply); err != nil || len(reply.Audit) == 0 {
		t.Fatalf("got %v for %d events, want the batch read", err, asks.MaxAuditEvents)
	}
	for _, body := range []string{
		batch(asks.MaxAuditEvents + 1),
		`{"interval_seconds":60,"contract_version":"1","audit":[]}`,
		`{"interval_seconds":60,"contract_version":"1","audit":null}`,
	} {
		if err := json.Unmarshal([]byte(body), &reply); !errors.Is(err, egret.ErrShape) {
			t.Fatalf("got %v, want the audit batch refused as out of shape", err)
		}
	}
}
