package connector_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
)

const expandField = "expand"

type leakPath struct {
	grant  string
	input  map[string]any
	answer vendortest.Answer
	limit  int64
	early  bool
}

func leakPaths() map[string]leakPath {
	id := map[string]any{"id": "a"}
	return map[string]leakPath{
		"success":  {grant: thingGet, input: id, answer: vendortest.Answer{Body: answerA}},
		"refusal":  {grant: headerTool, input: map[string]any{}},
		"401":      {grant: thingGet, input: id, answer: vendortest.Answer{Status: 401, Reflect: true}},
		"oversize": {grant: thingGet, input: id, answer: vendortest.Answer{Size: 200, Reflect: true}, limit: 64},
		"timeout":  {grant: thingGet, input: id, answer: vendortest.Answer{Body: answerA}, early: true},
		"redirect": {grant: thingGet, input: id, answer: vendortest.Answer{Location: "https://other.vendor.test/x"}},
		"failed block": {
			grant: messageOut, input: map[string]any{textField: "hi"},
			answer: vendortest.Answer{Body: `{"ok":false,"error":"channel_not_found"}`},
		},
	}
}

func TestAC22NoPathPutsTheKeyInAnEventALogLineOrASentence(t *testing.T) {
	for name, path := range leakPaths() {
		l := newLive(t, &connections.Live{MaxAnswer: path.limit, Retries: new(int)})
		l.server.Script(path.answer)
		ctx, cancel := context.WithCancel(context.Background())
		if path.early {
			cancel()
		}
		output, err := l.run(connector.WithOperation(ctx, "op_1"), t, path.grant, path.input)
		cancel()
		if name == "success" && err != nil {
			t.Fatalf("the success path must succeed, got %v", err)
		}
		said := l.logged.String()
		if err != nil {
			said += err.Error()
		}
		said += fmt.Sprint(output)
		if strings.Contains(said, vendorKey) {
			t.Errorf("the %s path leaked the key: %s", name, said)
		}
	}
}

func TestAC23AKeyInTheQueryAndAnEchoingVendorLeaveNoKeyInAnySentenceOrRecord(t *testing.T) {
	l := newLive(t, &connections.Live{Retries: new(int)})
	l.server.Script(vendortest.Answer{Status: 400, Reflect: true, Body: "echo " + vendorKey})
	ctx := connector.WithOperation(context.Background(), "op_2")
	_, err := l.run(ctx, t, thingGet, map[string]any{"id": "a", expandField: vendorKey})
	if err == nil || strings.Contains(err.Error(), vendorKey) || strings.Contains(l.logged.String(), vendorKey) {
		t.Errorf("a key in the query or an echoed body must stay out, got %v and %s", err, l.logged.String())
	}
}

func TestAC43ALiveCallEndsWithOneRecordNamingItsPartsAndNoKeyQueryOrBody(t *testing.T) {
	l := newLive(t, nil)
	l.server.Script(vendortest.Answer{Body: `{"id":"a","amount":5}`})
	ctx := connector.WithOperation(context.Background(), "op_3")
	if _, err := l.run(ctx, t, thingGet, map[string]any{"id": "a", expandField: "secret-query"}); err != nil {
		t.Fatal(err)
	}
	said := l.logged.String()
	if strings.Count(said, `msg="live connector call"`) != 1 {
		t.Fatalf("one record must end the call, got %s", said)
	}
	for _, part := range []string{
		"connection=pay", "tool=" + thingGet, "operation=op_3", "method=GET",
		"host=" + vendorHost, "status=200", "attempts=1", "duration=", "outcome=done",
	} {
		if !strings.Contains(said, part) {
			t.Errorf("the record must name %s, got %s", part, said)
		}
	}
	for _, kept := range []string{vendorKey, "secret-query", "amount"} {
		if strings.Contains(said, kept) {
			t.Errorf("the record must not hold %s, got %s", kept, said)
		}
	}
}
