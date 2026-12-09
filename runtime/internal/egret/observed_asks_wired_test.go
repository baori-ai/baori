package egret_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/observe"
	"github.com/baori-ai/baori/runtime/internal/schema"
)

type asksGuard struct{}

func (asksGuard) Counts(context.Context) (observe.Counts, error) { return observe.Counts{}, nil }

type asksClock struct{}

func (asksClock) Now() time.Time                             { return time.Unix(10, 0) }
func (asksClock) Sleep(context.Context, time.Duration) error { return nil }

// @obligation AC-38
// TestAC38NilObserverListersAddNothing proves an observer with no release or approval lister leaves both lists out,
// and one with listers carries what they give.
func TestAC38NilObserverListersAddNothing(t *testing.T) {
	refusals := observe.NewRefusals(asksClock{}, io.Discard, nil)
	bare := (&observe.Observer{Guard: asksGuard{}, Refusals: refusals}).Observe(t.Context(), egret.ObservedState{},
		time.Time{})
	if bare.RefusedReleases != nil || bare.Approvals != nil {
		t.Fatalf("got %+v, want nil listers to add nothing", bare)
	}
	want := asksState()
	listed := (&observe.Observer{
		Guard: asksGuard{}, Refusals: refusals,
		Releases:  func() []egret.RefusedRelease { return want.RefusedReleases },
		Approvals: func(context.Context) []egret.ApprovalDetail { return want.Approvals },
	}).Observe(t.Context(), egret.ObservedState{}, time.Time{})
	if !reflect.DeepEqual(listed.RefusedReleases, want.RefusedReleases) ||
		!reflect.DeepEqual(listed.Approvals, want.Approvals) {
		t.Fatalf("got %+v, want the listers' releases and approvals", listed)
	}
}

// @obligation AC-38
// TestAC38TheLocationDeployRouteAnswersTheDesiredCodes proves the gate deploy route carries its frozen pattern, the
// desired-upload body limit and path value, and by status exactly the refusals location-upload.json lists for it.
func TestAC38TheLocationDeployRouteAnswersTheDesiredCodes(t *testing.T) {
	route, desired := chain.LocationDeployRoute(), chain.DesiredRoute()
	if chain.LocationDeployPattern != "PUT /_baori/v1/locations/{location}/environments/{environment}/desired" ||
		route.Pattern != chain.LocationDeployPattern || route.MaxBody != desired.MaxBody || route.Param != desired.Param {
		t.Fatalf("got %+v, want the frozen pattern with the desired-upload body and path value", route)
	}
	var document struct {
		Paths map[string]struct {
			Put struct {
				Responses map[string]struct {
					Refusals []string `json:"x-baori-refusals"`
				} `json:"responses"`
			} `json:"put"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(asksSample(t, "../../schema/location-upload.json"), &document); err != nil {
		t.Fatal(err)
	}
	_, path, _ := strings.Cut(chain.LocationDeployPattern, " ")
	want := map[int][]string{}
	for status, answer := range document.Paths[path].Put.Responses {
		if code, _ := strconv.Atoi(status); len(answer.Refusals) > 0 {
			want[code] = answer.Refusals
		}
	}
	if !reflect.DeepEqual(route.Codes, want) || !slices.Contains(want[http.StatusBadGateway], "location-driver-failed") {
		t.Fatalf("got codes %v, want location-upload.json's %v", route.Codes, want)
	}
}

// @obligation AC-38
// TestAC38TheGoCheckAndTheSchemaAgree proves the asks state the Go types write validates against observed-state.json,
// and that an approval naming a person is refused by both the Go check and the schema.
func TestAC38TheGoCheckAndTheSchemaAgree(t *testing.T) {
	compiled, err := schema.CompileWithFormats("", asksSample(t, "../../schema/protocol/observed-state.json"),
		asksSample(t, "../../schema/common.json"))
	if err != nil {
		t.Fatalf("compiling observed-state: %v", err)
	}
	written := asksState()
	written.ContractVersion = egret.ContractVersion
	written.Freshness = egret.Freshness{
		IssuedAt: "2026-11-25T14:57:56Z", ExpiresAt: "2026-11-25T15:57:56Z", Nonce: "q2v7mF0xYp3LkT9wZbN4cA", Sequence: 2,
	}
	if problems := compiled.Validate(asksValue(t, asksMarshal(t, written))); len(problems) > 0 {
		t.Fatalf("got the written asks state refused by the schema: %v", problems)
	}
	written.Approvals[0].AskedRoles = []string{"sara.jansen@example.com"}
	if written.Valid() == nil || len(compiled.Validate(asksValue(t, asksMarshal(t, written)))) == 0 {
		t.Fatalf("got an approval naming a person accepted, want the Go check and the schema to refuse it")
	}
}

// @obligation AC-38
// TestAC38TheAuditBatchSampleFillsTheGoTypes proves the audit batch of the sync reply sample reads into AuditBatch and
// AuditEvent with no field left unknown and writes back to the same JSON, and the sync report carries the asks blocks
// under the same names as observed state.
func TestAC38TheAuditBatchSampleFillsTheGoTypes(t *testing.T) {
	var reply egret.Reply
	if err := json.Unmarshal(asksSample(t, "sync-reply-audit.json"), &reply); err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(strings.NewReader(string(reply.Audit)))
	decoder.DisallowUnknownFields()
	var batch egret.AuditBatch
	if err := decoder.Decode(&batch); err != nil || len(batch.Events) == 0 {
		t.Fatalf("got %v with %d events, want the sample batch read", err, len(batch.Events))
	}
	if got, want := asksValue(t, asksMarshal(t, batch)), asksValue(t, reply.Audit); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v written back, want the sample batch %v", got, want)
	}
	state := asksState()
	report := asksValue(t, asksMarshal(t, egret.SyncReport{ReportAsks: egret.ReportAsks{
		RefusedReleases: state.RefusedReleases, Approvals: state.Approvals, AuditConfirmation: state.AuditConfirmation,
		AsleepAt: state.AsleepAt, SettingsSchemaVersion: state.SettingsSchemaVersion,
	}}))
	observed := asksValue(t, asksMarshal(t, state))
	for _, field := range asksFields() {
		if !reflect.DeepEqual(report.(map[string]any)[field], observed.(map[string]any)[field]) {
			t.Fatalf("got report %s %v, want observed state's", field, report.(map[string]any)[field])
		}
	}
}
