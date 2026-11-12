package engine_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	fakeEUR     = "EUR"
	policiesKey = "policies"
	subjectKey  = "subject"
	orderIDRead = "order.id"
)

// citation is the line the example's fake reply adds for the first passage it is given, as its address and source.
func citation(input any) string {
	facts, _ := input.(map[string]any)
	found, _ := facts[policiesKey].([]any)
	if len(found) == 0 {
		return ""
	}
	first, _ := found[0].(map[string]any)
	source, _ := first["source"].(map[string]any)
	return fmt.Sprintf(" See %v (%v).", first["address"], source["name"])
}

func contractFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("../../../packages/contract/examples/refund"), name)
	if err != nil {
		t.Fatalf("reading %s from the refund example: %v", name, err)
	}
	return data
}

func refundPlan(t *testing.T) *plan.Plan {
	t.Helper()
	return decodePlan(t, string(contractFile(t, "plan.json")))
}

func refundTicket() map[string]any {
	return map[string]any{
		"id": "4812", subjectKey: "Refund for order 1042", freeTextKey: "The jacket arrived torn.",
		orderKey: "1042", customerKey: customerID,
	}
}

func mapTo(input any, reads ...string) func(wire.MapRequest) (wire.MapResponse, error) {
	return func(wire.MapRequest) (wire.MapResponse, error) {
		return wire.MapResponse{Input: input, Reads: reads}, nil
	}
}

func numberAt(c map[string]any, key, field string) float64 {
	object, _ := c[key].(map[string]any)
	number, _ := object[field].(float64)
	return number
}

// scriptRefund answers every path of the example plan the way the refund agent's worker would, for order 1042.
func scriptRefund(b *bench, total float64) {
	s := b.stub
	s.On("type", workertest.Script{
		Map: mapTo(map[string]any{subjectKey: "s", freeTextKey: "b"}, "input.subject", bodyRead),
		Fake: func(wire.FakeRequest) (wire.FakeResponse, error) {
			return wire.FakeResponse{Output: map[string]any{answerKey: refundTopic}, Cost: &events.Cost{
				Money: &plan.Money{Amount: 0.0004, Currency: fakeEUR}, TokensIn: 310, TokensOut: 12,
			}}, nil
		},
	})
	s.On("lookups.order", workertest.Script{
		Map: mapTo(map[string]any{orderKey: "1042"}, "input.orderId"),
		Execute: outputs(map[string]any{
			"id": "1042", totalKey: total, currencyKey: fakeEUR, "status": "delivered",
		}).Execute,
	})
	s.On("lookups.customer", workertest.Script{
		Map: mapTo(map[string]any{customerKey: customerID}, customerIDRead),
		Execute: outputs(map[string]any{
			"id": customerID, "name": customerName, "email": "n@x.example", "since": "2023",
		}).Execute,
	})
	scriptKept(s)
	scriptFraud(s)
	scriptDecision(s, total)
	scriptEnd(s)
}

func scriptKept(s *workertest.Stub) {
	s.On("customerNotes", workertest.Script{Map: mapTo(customerID, customerIDRead)})
	s.On("policies", workertest.Script{Map: mapTo("The jacket arrived torn.", bodyRead)})
	s.On("rememberCustomerNotes", workertest.Script{Map: func(req wire.MapRequest) (wire.MapResponse, error) {
		if req.Part == wire.PartWith {
			return wire.MapResponse{Input: map[string]any{lastTopicKey: refundTopic}, Reads: []string{topicRead}}, nil
		}
		return wire.MapResponse{Input: customerID, Reads: []string{customerIDRead}}, nil
	}})
	s.On("secondContact", workertest.Script{
		Map: mapTo(map[string]any{orderKey: "1042"}, orderIDRead),
		Condition: func(req wire.ConditionRequest) (wire.ConditionResponse, error) {
			return wire.ConditionResponse{Result: numberAt(req.Context, "customerNotes", "contacts") > 0}, nil
		},
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{Preview: "Second time about order 1042"}, nil
		},
	})
}

func scriptFraud(s *workertest.Stub) {
	s.On("fraud", workertest.Script{
		Map: mapTo(map[string]any{customerKey: customerID, totalKey: 140.0}, customerIDRead, orderTotalRead),
		Output: func(wire.OutputRequest) (wire.OutputResponse, error) {
			return wire.OutputResponse{Output: cleanVerdict()}, nil
		},
	})
	s.On("fraud.history", outputs(map[string]any{"count": 0.0, totalKey: 0.0}))
	s.On("fraud.verdict", outputs(cleanVerdict()))
}

func cleanVerdict() map[string]any {
	return map[string]any{"ok": true, "score": 0.05, "reason": "No recent refunds"}
}

func scriptDecision(s *workertest.Stub, total float64) {
	shown := map[string]any{orderKey: "1042", amountKey: total, subjectKind: customerName}
	s.On("largeRefund", workertest.Script{
		Map: mapTo(shown, orderTotalRead, orderIDRead, "customer.name"),
		Condition: func(req wire.ConditionRequest) (wire.ConditionResponse, error) {
			return wire.ConditionResponse{Result: numberAt(req.Context, "order", totalKey) > 100}, nil
		},
	})
	s.On("fourEyes", workertest.Script{
		Map: func(req wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{
				Input: map[string]any{orderKey: "1042", amountKey: numberAt(req.Context, "largeRefund", amountKey)},
				Reads: []string{orderTotalRead, "largeRefund.amount"},
			}, nil
		},
		Condition: func(req wire.ConditionRequest) (wire.ConditionResponse, error) {
			return wire.ConditionResponse{Result: numberAt(req.Context, "order", totalKey) > 1000}, nil
		},
	})
	s.On(refundPath, workertest.Script{
		Map: func(req wire.MapRequest) (wire.MapResponse, error) {
			amount := numberAt(req.Context, "largeRefund", amountKey)
			return wire.MapResponse{
				Input: map[string]any{orderKey: "1042", amountKey: amount},
				Reads: []string{orderIDRead, "largeRefund.amount"},
			}, nil
		},
		Execute: func(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			input, _ := req.Input.(map[string]any)
			return wire.ExecuteResponse{
				Output: map[string]any{"ok": true, amountKey: input[amountKey], referenceKey: "re_8Qz"},
			}, nil
		},
	})
}

func scriptEnd(s *workertest.Stub) {
	s.On("reply", workertest.Script{
		Map: func(req wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{
				Input: map[string]any{
					"name": customerName, orderKey: "1042", amountKey: 120.0, policiesKey: req.Context[policiesKey],
				},
				Reads: []string{orderIDRead, policiesKey},
			}, nil
		},
		Fake: func(req wire.FakeRequest) (wire.FakeResponse, error) {
			return wire.FakeResponse{Output: map[string]any{textKey: "Hi Nadia" + citation(req.Input)}, Cost: &events.Cost{
				Money: &plan.Money{Amount: 0.0031, Currency: fakeEUR}, TokensIn: 820, TokensOut: 64,
			}}, nil
		},
	})
	s.On("refundIssued", workertest.Script{
		Map: mapTo(map[string]any{orderKey: "1042"}, orderIDRead, "refund.amount"),
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{Preview: "Refunded on order 1042"}, nil
		},
	})
	s.On("", workertest.Script{
		Output: func(req wire.OutputRequest) (wire.OutputResponse, error) {
			return wire.OutputResponse{Output: map[string]any{
				"refunded": true, amountKey: numberAt(req.Context, refundPath, amountKey), "reply": req.Context["reply"],
			}}, nil
		},
	})
}

// exampleStartedPaths reads the STEP_STARTED order out of the example stream.
func exampleStartedPaths(t *testing.T) []string {
	t.Helper()
	paths := []string{}
	for line := range strings.SplitSeq(strings.TrimSpace(string(contractFile(t, "events.jsonl"))), "\n") {
		var event events.Event
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatalf("reading the example stream: %v", err)
		}
		if event.Type == events.TypeStepStarted {
			paths = append(paths, event.StepName)
		}
	}
	return paths
}

func withKeptLines(paths []string) []string {
	notify := slices.Index(paths, "refundIssued")
	kept := append([]string{"customerNotes", policiesKey}, paths[:notify]...)
	kept = append(kept, "rememberCustomerNotes", "secondContact")
	return append(kept, paths[notify:]...)
}

// groupOrderFree sorts each run of paths under the parallel group, whose children start in no fixed order.
func groupOrderFree(paths []string) []string {
	sorted := slices.Clone(paths)
	first := slices.IndexFunc(sorted, func(path string) bool { return strings.HasPrefix(path, "lookups.") })
	if first >= 0 {
		slices.Sort(sorted[first : first+2])
	}
	return sorted
}
