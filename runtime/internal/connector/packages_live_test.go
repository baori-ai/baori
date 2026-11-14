package connector_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
)

const (
	stripeHost  = "api.stripe.com"
	slackHost   = "slack.com"
	refundTool  = "stripe/create-refund"
	postTool    = "slack/post-message"
	createdRe   = `{"id":"re_1","object":"refund","amount":1200,"currency":"eur","created":1}`
	stripeName  = "stripe"
	stripePin   = "2024-06-20"
	chargeID    = "ch_1"
	notFound    = `{"ok":false,"error":"channel_not_found"}`
	chargeField = "charge"
)

// firstParty is the guard holding the tools the build makes from the Stripe and Slack packages, called through the
// fence to the fixture standing in for both vendors.
func firstParty(t *testing.T) (*connector.Executor, *vendortest.Server) {
	t.Helper()
	tools, err := connections.LoadTools("testdata/first-party-tools.json")
	if err != nil {
		t.Fatal(err)
	}
	s := vendortest.New(stripeHost, slackHost)
	t.Cleanup(s.Close)
	table := &connections.Table{Format: 1, Connections: map[string]connections.Connection{
		stripeName: {
			Driver: stripeName, Hosts: []string{stripeHost}, Server: "https://" + stripeHost,
			Env: []connections.EnvKey{{Setting: keySetting, Key: "STRIPE_KEY"}}, Headers: map[string]string{
				"Stripe-Version": stripePin,
			},
		},
		"slack": {
			Driver: "slack", Hosts: []string{slackHost}, Server: "https://" + slackHost,
			Env: []connections.EnvKey{{Setting: keySetting, Key: "SLACK_KEY"}},
		},
	}}
	resolver := vendortest.NewResolver().Answer(stripeHost, "203.0.113.20").Answer(slackHost, "203.0.113.21")
	return &connector.Executor{Tools: tools, Source: connector.Source{
		Table: table, Logger: slog.New(slog.DiscardHandler),
		Env:   func(string) string { return vendorKey },
		Fence: connections.Fence{Resolver: resolver, Dial: s.Dial, Roots: s.Roots()},
	}}, s
}

func callFirstParty(t *testing.T, e *connector.Executor, grant string, input map[string]any) (any, error) {
	t.Helper()
	tool, ok := e.Tools.Find(grant)
	if !ok {
		t.Fatalf("%s is not among the built tools", grant)
	}
	return e.Run(connector.WithOperation(context.Background(), "op-13"), tool, input)
}

func TestAC13AStripeRefundDroppedAfterItExecutedIsAskedOnceMoreAndReplayed(t *testing.T) {
	e, s := firstParty(t)
	s.Script(vendortest.Answer{Execute: true, Drop: true, Body: createdRe}, vendortest.Answer{Execute: true})
	output, err := callFirstParty(t, e, refundTool, map[string]any{chargeField: chargeID, "amount": float64(1200)})
	if err != nil || output.(map[string]any)["id"] != "re_1" {
		t.Fatalf("the refund must succeed with the first result, got %v %v", output, err)
	}
	expectOneKeyOneBody(t, s)
}

func expectOneKeyOneBody(t *testing.T, s *vendortest.Server) {
	t.Helper()
	seen := s.Seen()
	if len(seen) != 2 || s.Executed() != 1 {
		t.Fatalf("two requests and one execution, got %d and %d", len(seen), s.Executed())
	}
	for _, one := range seen {
		if one.Header.Get("Idempotency-Key") != "op-13" || !bytes.Equal(one.Body, seen[0].Body) ||
			one.Path != "/v1/refunds" || one.Header.Get("Stripe-Version") != stripePin {
			t.Errorf("both requests must carry one key, one body and the pinned version, got %+v", one)
		}
	}
	if string(seen[0].Body) != "amount=1200&charge=ch_1" {
		t.Errorf("the refund must be sent as a form, got %s", seen[0].Body)
	}
}

func TestAC15ASlackPostMessageDroppedAfterSendIsUnknownWithNoRetry(t *testing.T) {
	e, s := firstParty(t)
	s.Script(vendortest.Answer{Execute: true, Drop: true})
	_, err := callFirstParty(t, e, postTool, map[string]any{"channel": "C1", "text": "hi"})
	if err == nil || isStated(err) {
		t.Errorf("a dropped post must leave its outcome unknown, got %v", err)
	}
	if len(s.Seen()) != 1 || s.Executed() != 1 {
		t.Errorf("one request and no retry, got %d requests", len(s.Seen()))
	}
}

func TestAC44ASlackAnswerWithOkFalseIsAStatedFailureWithItsReason(t *testing.T) {
	e, s := firstParty(t)
	s.Script(vendortest.Answer{Execute: true, Body: notFound})
	_, err := callFirstParty(t, e, postTool, map[string]any{"channel": "C1", "text": "hi"})
	if !isStated(err) || !strings.Contains(err.Error(), "channel_not_found") {
		t.Errorf("ok false must be a stated failure naming its reason, got %v", err)
	}
	if len(s.Seen()) != 1 || s.Seen()[0].Path != "/api/chat.postMessage" {
		t.Errorf("one post to chat.postMessage, got %+v", s.Seen())
	}
}
