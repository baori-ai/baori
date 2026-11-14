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
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	payConnection = "pay"
	payHost       = "api.vendor.test"
	payKeyName    = "PAY_KEY"
	payKey        = "sk_test_engine_sentinel_77"
	payRefund     = "pay/create-refund"
	payGet        = "pay/get-thing"
	payPost       = "pay/post-message"
	thingAnswer   = `{"id":"th_1"}`
	payGrants     = `["pay:read","pay:write"]`
	payObject     = `{"type":"object","required":["id"],"properties":{"id":{"type":"string"}}}`
	payAsk        = `{"id":"large","kind":"approval","title":"Approve it","approvers":["support-lead"],"count":1,` +
		`"via":{"email":true},"within":"2d","otherwise":{"action":"stop","reason":"no approval"},"binds":"refund"}`
	payWrite = `{"id":"refund","kind":"tool","tool":"pay/create-refund","access":"write","connection":"pay",` +
		`"hosts":["api.vendor.test"]}`
	payRead = `{"id":"thing","kind":"tool","tool":"pay/get-thing","access":"read","connection":"pay",` +
		`"hosts":["api.vendor.test"]}`
)

// vendorLive is a live engine whose connector calls the fixture vendor through the fence, counting key reads.
type vendorLive struct {
	vendor *vendortest.Server
	reads  *atomic.Int32
}

func payPlan(steps string) string {
	return `{"plan":1,"agent":"demo","version":"1.0.0","input":{},"connections":` + payGrants + `,"steps":[` +
		steps + `]}`
}

func payTools() *connections.Tools {
	input := json.RawMessage(`{"type":"object","properties":{"charge":{"type":"string"},"id":{"type":"string"}}}`)
	return &connections.Tools{Format: connections.ToolsFormat, Tools: map[string]connections.Tool{
		payRefund: {
			Connection: payConnection, Source: connections.SourcePackage, Access: "write", Method: "POST",
			Path: "/v1/refunds", Input: input, Output: json.RawMessage(payObject), Hash: createHash,
			Request: &connections.Request{
				Body: "flat", Encoding: "form",
				Idempotency: &connections.Idempotency{Header: vendortest.IdempotencyHeader},
			},
		},
		payPost: {
			Connection: payConnection, Source: connections.SourceOpenAPI, Access: "write", Method: "POST",
			Path: "/api/chat.postMessage", Input: input, Output: json.RawMessage(payObject), Hash: createHash,
			Request: &connections.Request{Body: "flat"},
		},
		payGet: {
			Connection: payConnection, Source: connections.SourceOpenAPI, Access: readAccess, Method: "GET",
			Path: "/v1/things/{id}", Input: input, Output: json.RawMessage(payObject), Hash: searchHash,
			Request: &connections.Request{In: map[string]string{"id": "path"}, Body: "none"},
		},
	}}
}

func onVendorEngine(b *bench) *vendorLive {
	b.t.Helper()
	vendor := vendortest.New(payHost)
	b.t.Cleanup(vendor.Close)
	table := &connections.Table{Format: connections.Format, Connections: map[string]connections.Connection{
		payConnection: {
			Driver: "stripe", Hosts: []string{payHost}, Server: "https://" + payHost,
			Env: []connections.EnvKey{{Setting: "key", Key: payKeyName}},
		},
	}}
	reads := &atomic.Int32{}
	source := connector.Source{
		Table: table, Fence: connections.Fence{
			Resolver: vendortest.NewResolver().Answer(payHost, "203.0.113.10"), Dial: vendor.Dial, Roots: vendor.Roots(),
		},
		Env: func(key string) string {
			if key == payKeyName {
				reads.Add(1)
				return payKey
			}
			return ""
		},
	}
	b.engine.Close()
	b.engine = engine.New(engine.Options{
		Store: b.store, Worker: b.stub, Hub: b.hub, Mode: engine.ModeLive, IDs: b.ids, Connections: table,
		Tools: payTools(), Logger: discardLogger(), Approvers: approverstest.Shop(),
		Connector: &connector.Live{HTTP: &connector.Executor{Source: source, Tools: payTools()}},
	})
	b.stub.On("refund", workertest.Script{Map: func(wire.MapRequest) (wire.MapResponse, error) {
		return wire.MapResponse{Input: map[string]any{"charge": "ch_1"}}, nil
	}})
	b.stub.On("thing", workertest.Script{Map: func(wire.MapRequest) (wire.MapResponse, error) {
		return wire.MapResponse{Input: map[string]any{"id": "th_1"}}, nil
	}})
	return &vendorLive{vendor: vendor, reads: reads}
}

func TestALiveReadOfAnAPIDescriptionToolRunsThroughTheGuardAndNeverTheWorker(t *testing.T) {
	inBubble(t, func(b *bench) {
		v := onVendorEngine(b)
		v.vendor.Script(vendortest.Answer{Body: thingAnswer})
		runID := b.runToRest(decodePlan(t, grantedPlan(payGrants, payRead)), map[string]any{})
		expect(t, "status", b.status(runID), store.RunCompleted)
		expect(t, "output", asText(t, b.stepResult(runID, "thing").Output), `{"id":"th_1"}`)
		expect(t, "worker executes", len(b.stub.CallsTo(workertest.EndpointExecute, "thing")), 0)
		expect(t, "vendor path", v.vendor.Seen()[0].Path, "/v1/things/th_1")
	})
}

func TestAC19AC20AnApprovalGatedWriteReachesTheVendorAndReadsTheKeyOnlyAfterTheBoundApproval(t *testing.T) {
	inBubble(t, func(b *bench) {
		v := onVendorEngine(b)
		v.vendor.Script(vendortest.Answer{Execute: true, Body: `{"id":"re_1"}`})
		runID := b.runToRest(decodePlan(t, payPlan(payAsk+","+payWrite)), map[string]any{})
		expect(t, "status while waiting", b.status(runID), store.RunWaiting)
		expect(t, "requests while waiting", len(v.vendor.Seen()), 0)
		expect(t, "key reads while waiting", int(v.reads.Load()), 0)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		expect(t, "status", b.status(runID), store.RunCompleted)
		expect(t, "executions", v.vendor.Executed(), 1)
		expect(t, "key reads after the bound approval", int(v.reads.Load()), 1)
		operation := named(b.events(runID), events.NameApprovalRequested)[0].Value[keyOperationID]
		expect(t, "idempotency key", v.vendor.Seen()[0].Header.Get(vendortest.IdempotencyHeader), operation.(string))
	})
}

func TestAC19AC20ADeclinedApprovalSendsNothingAndReadsNoKey(t *testing.T) {
	inBubble(t, func(b *bench) {
		v := onVendorEngine(b)
		runID := b.runToRest(decodePlan(t, payPlan(payAsk+","+payWrite)), map[string]any{})
		declined := approveWith(nil)
		declined.Decision = store.ApprovalDeclined
		b.answer(pendingApproval(b).ID, declined)
		if status := b.status(runID); status == store.RunCompleted || status == store.RunWaiting {
			t.Errorf("a declined write must end its step, got %s", status)
		}
		expect(t, "requests", len(v.vendor.Seen()), 0)
		expect(t, "key reads on denial", int(v.reads.Load()), 0)
	})
}

func TestAC21AStepRefusedBeforeAuthorizationNeverReadsTheKey(t *testing.T) {
	inBubble(t, func(b *bench) {
		v := onVendorEngine(b)
		ungranted := b.runToRest(decodePlan(t, grantedPlan(`["pay:read"]`, payWrite)), map[string]any{})
		expect(t, "ungranted status", b.status(ungranted), store.RunFailed)
		b.stub.On("thing", workertest.Script{Map: func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: map[string]any{"id": 7}}, nil
		}})
		refused := b.runToRest(decodePlan(t, grantedPlan(payGrants, payRead)), map[string]any{})
		expect(t, "refused input status", b.status(refused), store.RunFailed)
		expect(t, "requests", len(v.vendor.Seen()), 0)
		expect(t, "key reads", int(v.reads.Load()), 0)
	})
}
