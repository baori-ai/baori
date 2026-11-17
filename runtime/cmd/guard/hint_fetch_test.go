package main

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/entries"
)

const (
	getPayment = "get-payment"
	mollie     = "mollie"
)

// readsPayments is a live connector that answers every call with the tool it was asked to run.
type readsPayments struct{}

func (readsPayments) Call(_ context.Context, tool connections.Tool, input any) (any, error) {
	return map[string]any{"tool": tool.Name, "input": input}, nil
}

func TestTD01M7MF8XB2AC9TheGuardReadsAHintItemOnlyWithTheRouteCompiledReadTool(t *testing.T) {
	if hintFetcher(nil, nil) != nil {
		t.Fatal("a guard on fakes reads hint items")
	}
	tools := &connections.Tools{Tools: map[string]connections.Tool{
		"mollie/get-payment":   {Connection: mollie, Access: "read", Name: getPayment},
		"mollie/create-refund": {Connection: mollie, Access: "write", Name: "create-refund"},
	}}
	fetch := hintFetcher(readsPayments{}, tools)
	route := entries.Route{Signing: &entries.Signing{Connection: mollie, Fetch: getPayment}}
	got, err := fetch(context.Background(), route, map[string]any{"id": "tr_1"})
	if fields, _ := got.(map[string]any); err != nil || fields["tool"] != getPayment {
		t.Fatalf("the read gave %v and %v", got, err)
	}
	for _, name := range []string{"create-refund", "list-payments"} {
		route.Signing.Fetch = name
		if _, err := fetch(context.Background(), route, nil); err == nil {
			t.Errorf("the guard read a hint item with %s, which is not a compiled read tool", name)
		}
	}
}
