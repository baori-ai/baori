package connector_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
)

const (
	vendorHost = "api.vendor.test"
	vendorKey  = "sk_test_sentinel_4f1c"
	thingGet   = "pay/get-thing"
	refundPost = "pay/create-refund"
	messageOut = "pay/post-message"
	headerTool = "pay/with-header"
	payName    = "pay"
	keySetting = "key"
	textField  = "text"
	answerA    = `{"id":"a"}`
)

type live struct {
	executor *connector.Executor
	server   *vendortest.Server
	reads    *atomic.Int32
	logged   *bytes.Buffer
}

func schemaOf(text string) json.RawMessage {
	return json.RawMessage(text)
}

func liveTools() *connections.Tools {
	thing := `{"type":"object","required":["id"],"additionalProperties":false,"properties":{"id":{"type":"string"},` +
		`"amount":{"type":"integer"}}}`
	message := `{"type":"object","required":["ok"],"properties":{"ok":{"type":"boolean"},"error":{"type":"string"}}}`
	return &connections.Tools{Format: 1, Tools: map[string]connections.Tool{
		thingGet: {
			Connection: payName, Source: connections.SourcePackage, Access: "read", Method: http.MethodGet,
			Path: "/v1/things/{id}", Input: schemaOf(`{"type":"object","properties":{"id":{"type":"string"},` +
				`"expand":{"type":"string"}}}`), Output: schemaOf(thing), Hash: "sha256:get",
			Request: &connections.Request{In: map[string]string{"id": "path", "expand": "query"}, Body: "none"},
		},
		refundPost: {
			Connection: payName, Source: connections.SourcePackage, Access: "write", Method: http.MethodPost,
			Path: "/v1/refunds", Input: schemaOf(`{"type":"object","properties":{"charge":{"type":"string"},` +
				`"metadata":{"type":"object"}}}`), Output: schemaOf(thing), Hash: "sha256:refund",
			Request: &connections.Request{
				Body: "flat", Encoding: "form",
				Idempotency: &connections.Idempotency{Header: vendortest.IdempotencyHeader},
			},
		},
		messageOut: {
			Connection: payName, Source: connections.SourceOpenAPI, Access: "write", Method: http.MethodPost,
			Path: "/api/chat.postMessage", Input: schemaOf(`{"type":"object","properties":{"text":{"type":"string"}}}`),
			Output: schemaOf(message), Hash: "sha256:message",
			Request: &connections.Request{
				Body: "flat", Encoding: "json",
				Failed: &connections.Failed{Field: "ok", Equals: false, Reason: "error"},
			},
		},
		headerTool: {
			Connection: payName, Source: connections.SourceOpenAPI, Access: "read", Method: http.MethodGet,
			Path: "/v1/x", Input: schemaOf(`{"type":"object"}`), Output: schemaOf(`{"type":"object"}`),
			Hash: "sha256:header", Request: &connections.Request{Refused: "its parameter X-Account is a header, " +
				"which the guard does not send live"},
		},
	}}
}

func newLive(t *testing.T, policy *connections.Live) *live {
	t.Helper()
	s := vendortest.New(vendorHost, "other.vendor.test")
	t.Cleanup(s.Close)
	table := &connections.Table{Format: 1, Connections: map[string]connections.Connection{payName: {
		Driver: stripeName, Hosts: []string{vendorHost, "other.vendor.test"}, Server: "https://" + vendorHost,
		Env:  []connections.EnvKey{{Setting: keySetting, Key: "PAY_KEY"}},
		Live: policy, Headers: map[string]string{"Stripe-Version": stripePin},
	}}}
	resolver := vendortest.NewResolver().Answer(vendorHost, "203.0.113.10").Answer("other.vendor.test",
		"203.0.113.11")
	reads := &atomic.Int32{}
	logged := &bytes.Buffer{}
	executor := &connector.Executor{Tools: liveTools(), Source: connector.Source{
		Table: table, Logger: slog.New(slog.NewTextHandler(logged, nil)),
		Env: func(key string) string {
			if key == "PAY_KEY" {
				reads.Add(1)
				return vendorKey
			}
			return ""
		},
		Fence: connections.Fence{Resolver: resolver, Dial: s.Dial, Roots: s.Roots()},
	}}
	return &live{executor: executor, server: s, reads: reads, logged: logged}
}

func (l *live) run(ctx context.Context, t *testing.T, grant string, input map[string]any) (any, error) {
	t.Helper()
	tool, _ := l.executor.Tools.Find(grant)
	return l.executor.Run(ctx, tool, input)
}

func isStated(err error) bool {
	var failure *connector.Failure
	return errors.As(err, &failure)
}

func TestAReadIsCalledLiveFromItsRequestBlockSignedInWithTheKeyTakenOut(t *testing.T) {
	l := newLive(t, nil)
	l.server.Script(vendortest.Answer{Body: `{"id":"th_1 ` + vendorKey + `","amount":5}`})
	output, err := l.run(context.Background(), t, thingGet, map[string]any{"id": "th 1", "expand": "a b"})
	if err != nil || output.(map[string]any)["id"] != "th_1 [PAY_KEY removed]" {
		t.Fatalf("the read must answer with the key taken out, got %v %v", output, err)
	}
	seen := l.server.Seen()[0]
	if seen.Path != "/v1/things/th 1" || seen.Query != "expand=a+b" || seen.Header.Get("Authorization") !=
		"Bearer "+vendorKey || seen.Header.Get("Stripe-Version") != stripePin || len(seen.Body) != 0 {
		t.Errorf("the request must follow the block, got %+v", seen)
	}
}

func TestAC4ARedirectIsRefusedAndTheSecondHostGetsNothing(t *testing.T) {
	for grant, requests := range map[string]int{thingGet: 1, messageOut: 1, refundPost: 2} {
		l := newLive(t, nil)
		l.server.Script(vendortest.Answer{Location: "https://other.vendor.test/steal"})
		_, err := l.run(connector.WithOperation(context.Background(), "op-1"), t, grant,
			map[string]any{"id": "th_1", chargeField: chargeID, textField: "hi"})
		if err == nil || !strings.Contains(err.Error(), "follows no redirect") || isStated(err) != (grant == thingGet) {
			t.Errorf("%s: a redirect must fail a read as stated and leave a write unknown, got %v", grant, err)
		}
		for _, seen := range l.server.Seen() {
			if seen.Host == "other.vendor.test" {
				t.Errorf("%s: the second host must receive nothing, got %+v", grant, seen)
			}
		}
		if len(l.server.Seen()) != requests {
			t.Errorf("%s: %d requests, got %d", grant, requests, len(l.server.Seen()))
		}
	}
}

func TestAC4AWriteAnswered303IsUnknownAndParks(t *testing.T) {
	l := newLive(t, nil)
	l.server.Script(vendortest.Answer{
		Status: http.StatusSeeOther, Execute: true,
		Header: map[string]string{"Location": "https://" + vendorHost + "/v1/refunds/re_1"},
	})
	_, err := l.run(operation(), t, messageOut, map[string]any{textField: "hi"})
	if err == nil || isStated(err) || l.server.Executed() != 1 || len(l.server.Seen()) != 1 {
		t.Errorf("a write answered 303 must park after one request, got %v and %d", err, len(l.server.Seen()))
	}
}

func TestAC5AnAnswerPastTheCapIsRefusedWithTheSizeSentence(t *testing.T) {
	l := newLive(t, &connections.Live{MaxAnswer: 64})
	l.server.Script(vendortest.Answer{Size: 65}, vendortest.Answer{Size: 4096, Chunked: true})
	for range 2 {
		if _, err := l.run(context.Background(), t, thingGet, map[string]any{"id": "a"}); err == nil ||
			!strings.Contains(err.Error(), "larger than the connection allows") {
			t.Errorf("an answer past the cap must be refused, got %v", err)
		}
	}
}

func TestAC6AnOversizedFailureThatReflectsTheKeyCarriesNeitherBodyNorHeader(t *testing.T) {
	l := newLive(t, &connections.Live{MaxAnswer: 64, Retries: new(int)})
	l.server.Script(vendortest.Answer{Status: 500, Body: strings.Repeat("x", 80), Reflect: true})
	_, err := l.run(context.Background(), t, thingGet, map[string]any{"id": "a"})
	if err == nil || strings.Contains(err.Error(), vendorKey) || strings.Contains(err.Error(), "xxx") {
		t.Errorf("the sentence must hold no body and no key, got %v", err)
	}
	if strings.Contains(l.logged.String(), vendorKey) {
		t.Errorf("the record must hold no key, got %s", l.logged.String())
	}
}

func TestAC18AnAnswerThatFailsTheOutputSchemaFailsTheStepWithItsSentence(t *testing.T) {
	answers := map[string]vendortest.Answer{
		"a missing field": {Body: `{"amount":5}`},
		"a wrong type":    {Body: `{"id":5}`},
		"an extra field":  {Body: `{"id":"a","secret":"b"}`},
		"no JSON":         {Body: `{"id":`},
	}
	for name, answer := range answers {
		l := newLive(t, nil)
		l.server.Script(answer)
		output, err := l.run(context.Background(), t, thingGet, map[string]any{"id": "a"})
		if output != nil || !errors.Is(err, connector.ErrAnswer) && !strings.Contains(err.Error(), "refused") {
			t.Errorf("%s must fail with the output schema sentence, got %v %v", name, output, err)
		}
	}
}

func TestAC24AToolWithAHeaderParameterRefusesWithItsSentenceAndReadsNoKey(t *testing.T) {
	l := newLive(t, nil)
	tool, _ := l.executor.Tools.Find(headerTool)
	if err := l.executor.Expresses(tool); !errors.Is(err, connector.ErrNotExpressed) ||
		!strings.Contains(err.Error(), "X-Account is a header") {
		t.Errorf("the tool must not be expressed, with its sentence, got %v", err)
	}
	if _, err := l.run(context.Background(), t, headerTool, map[string]any{}); !isStated(err) ||
		!strings.Contains(err.Error(), "X-Account is a header") {
		t.Errorf("a live run must refuse it with its sentence, got %v", err)
	}
	if l.reads.Load() != 0 || len(l.server.Seen()) != 0 {
		t.Errorf("no key read and nothing sent, got %d reads and %d requests", l.reads.Load(), len(l.server.Seen()))
	}
}

func TestAC26AHostilePathValueStaysInItsSegmentOrFailsTheStep(t *testing.T) {
	for _, value := range []string{"../admin", "a/b", "https://evil.test", "@evil.test", "..", "x?y=1#z"} {
		l := newLive(t, nil)
		l.server.Script(vendortest.Answer{Body: answerA})
		_, err := l.run(context.Background(), t, thingGet, map[string]any{"id": value})
		for _, seen := range l.server.Seen() {
			if seen.Host != vendorHost || !strings.HasPrefix(seen.Path, "/v1/things/") ||
				strings.Count(seen.Path, "/") != 3 && !strings.Contains(url.PathEscape(value), "%2F") {
				t.Errorf("%q must stay one segment on the declared host, got %+v", value, seen)
			}
		}
		if err != nil && (!isStated(err) || len(l.server.Seen()) != 0) {
			t.Errorf("%q refused must fail as stated with nothing sent, got %v", value, err)
		}
	}
}

func TestAC44AnAnswerWithTheFailedFieldIsAStatedFailureWithItsReason(t *testing.T) {
	l := newLive(t, nil)
	l.server.Script(vendortest.Answer{Body: notFound, Execute: true})
	_, err := l.run(connector.WithOperation(context.Background(), "op-1"), t, messageOut,
		map[string]any{textField: "hi"})
	var failure *connector.Failure
	if !errors.As(err, &failure) || !failure.Untrusted || !strings.Contains(failure.Message, "channel_not_found") {
		t.Errorf("ok=false must be a stated failure with its reason, got %v", err)
	}
}
