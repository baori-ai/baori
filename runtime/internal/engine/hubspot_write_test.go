package engine_test

import (
	"encoding/json"
	"sync/atomic"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/approvers/approverstest"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	crmName    = "hubspot"
	crmHost    = "api.hubapi.test"
	crmKeyName = "HUBSPOT_TEST_KEY"
	crmStep    = `"connection":"hubspot","hosts":["api.hubapi.test"]`
	crmGrants  = `["hubspot:read","hubspot:write"]`
	crmRead    = `{"id":"contact","kind":"tool","tool":"hubspot/get-contact","access":"read",` + crmStep +
		`,"untrusted":true}`
	crmNote    = `{"id":"note","kind":"tool","tool":"hubspot/create-note","access":"write",` + crmStep + `}`
	crmContact = `{"id":"501","properties":{"firstname":"Robin","email":"robin.example@example.com"}}`
	noteStep   = "note"
	noteText   = "Thanks for writing, Robin."
	contactKey = "contactId"
	crmSetting = "key"
)

func crmPlan() string {
	return `{"plan":1,"agent":"follow-up","version":"1.0.0","input":{},"connections":` + crmGrants +
		`,"steps":[` + crmRead + "," + deskAsk(noteStep) + "," + crmNote + `]}`
}

func noteOf(target, body string, association ...map[string]any) map[string]any {
	item := map[string]any{"to": map[string]any{"id": target}}
	if len(association) > 0 {
		item["types"] = []any{association[0]}
	}
	return map[string]any{
		"properties":   map[string]any{"hs_note_body": body, "hs_timestamp": "2026-11-15T09:00:00Z"},
		"associations": []any{item},
	}
}

func onHubSpotEngine(b *bench) *vendorLive {
	b.t.Helper()
	tools, err := connections.LoadTools("../connector/testdata/hubspot-tools.json")
	if err != nil {
		b.t.Fatal(err)
	}
	vendor := vendortest.New(crmHost)
	b.t.Cleanup(vendor.Close)
	table := &connections.Table{Format: connections.Format, Connections: map[string]connections.Connection{
		crmName: {
			Driver: crmName, Hosts: []string{crmHost}, Server: "https://" + crmHost,
			Env: []connections.EnvKey{{Setting: crmSetting, Key: crmKeyName}},
		},
	}}
	reads := &atomic.Int32{}
	source := connector.Source{
		Table: table, Fence: connections.Fence{
			Resolver: vendortest.NewResolver().Answer(crmHost, "203.0.113.12"), Dial: vendor.Dial, Roots: vendor.Roots(),
		},
		Env: func(key string) string {
			if key == crmKeyName {
				reads.Add(1)
				return "fake-hubspot-key"
			}
			return ""
		},
	}
	b.engine.Close()
	b.engine = engine.New(engine.Options{
		Store: b.store, Worker: b.stub, Hub: b.hub, Mode: engine.ModeLive, IDs: b.ids, Connections: table,
		Tools: tools, Logger: discardLogger(), Approvers: approverstest.Shop(),
		Connector: &connector.Live{HTTP: &connector.Executor{Source: source, Tools: tools}},
	})
	b.stub.On("contact", mapsTo(map[string]any{contactKey: "501"}))
	return &vendorLive{vendor: vendor, reads: reads}
}

func TestAC15ANoteWaitsForItsBoundApprovalWithItsAssociationFilledAndIsSentOnce(t *testing.T) {
	inBubble(t, func(b *bench) {
		v := onHubSpotEngine(b)
		v.vendor.Script(vendortest.Answer{Body: crmContact}, vendortest.Answer{Execute: true, Body: `{"id":"902"}`})
		b.stub.On(noteStep, mapsTo(noteOf("501", noteText)))
		runID := b.runToRest(decodePlan(t, crmPlan()), map[string]any{})
		expect(t, "status while waiting", b.status(runID), store.RunWaiting)
		expect(t, "requests while waiting", len(v.vendor.Seen()), 1)
		contact := map[string]any{"associationCategory": "HUBSPOT_DEFINED", "associationTypeId": float64(202)}
		approval := pendingApproval(b)
		expect(t, "bound input", asText(t, approval.Proposed), asText(t, noteOf("501", noteText, contact)))
		b.answer(approval.ID, approveWith(nil))
		b.engine.Wait()
		expect(t, "status", b.status(runID), store.RunCompleted)
		expect(t, "write executions", v.vendor.Executed(), 1)
		seen := v.vendor.Seen()
		var sent map[string]any
		_ = json.Unmarshal(seen[len(seen)-1].Body, &sent)
		expect(t, "sent", asText(t, sent), asText(t, noteOf("501", noteText, contact)))
	})
}

func TestAC15ANoteChangedAfterItsApprovalInBodyTargetOrAssociationIsNotSent(t *testing.T) {
	deal := map[string]any{"associationCategory": "HUBSPOT_DEFINED", "associationTypeId": float64(214)}
	cases := map[string]map[string]any{
		"the body":        noteOf("501", "Changed text"),
		"the target id":   noteOf("502", noteText),
		"the association": noteOf("501", noteText, deal),
	}
	for name, executed := range cases {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				v := onHubSpotEngine(b)
				v.vendor.Script(vendortest.Answer{Body: crmContact})
				b.stub.On(noteStep, mapsInTurn(noteOf("501", noteText), executed))
				runID := b.runToRest(decodePlan(t, crmPlan()), map[string]any{})
				b.answer(pendingApproval(b).ID, approveWith(nil))
				if b.status(runID) == store.RunCompleted {
					t.Fatalf("a note whose %s changed after its approval must not complete", name)
				}
				expect(t, "write executions", v.vendor.Executed(), 0)
			})
		})
	}
}

func TestAC15ANoteWithNoApprovalSendsNothing(t *testing.T) {
	inBubble(t, func(b *bench) {
		v := onHubSpotEngine(b)
		v.vendor.Script(vendortest.Answer{Body: crmContact})
		b.stub.On(noteStep, mapsTo(noteOf("501", noteText)))
		runID := b.runToRest(decodePlan(t, crmPlan()), map[string]any{})
		declined := approveWith(nil)
		declined.Decision = store.ApprovalDeclined
		b.answer(pendingApproval(b).ID, declined)
		if b.status(runID) == store.RunCompleted {
			t.Fatal("a declined note must not complete")
		}
		expect(t, "requests", len(v.vendor.Seen()), 1)
		expect(t, "write executions", v.vendor.Executed(), 0)
	})
}
