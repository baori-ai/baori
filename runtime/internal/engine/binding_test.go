package engine_test

import (
	"errors"
	"maps"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	failingAsk = `{"id":"large","kind":"approval","approvers":["lead"],"via":{"email":true},"binds":"refund",` +
		`"condition":{"reads":["order.total"]}`
	plainBind = `{"id":"large","kind":"approval","approvers":["lead"],"via":{"email":true},"binds":"refund"}`
	loneWrite = `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write"}`
)

func brokenCondition() workertest.Script {
	return workertest.Script{Condition: conditionBroken()}
}

// carryOn is how an approval's step can let the plan go on after it fails.
type carryOn struct {
	name string
	rest string
}

func planCarriesOn() []carryOn {
	return []carryOn{
		{"optional", `,"optional":true}`},
		{"otherwise continue", `,"otherwise":{"action":"continue"}}`},
	}
}

// @obligation AC-26
func TestAFailedApprovalRefusesItsWriteEvenWhenThePlanCarriesOn(t *testing.T) {
	for _, tc := range planCarriesOn() {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				t := b.t
				b.stub.On(askPath, brokenCondition())
				executeScript(b, "1042", noAnswer)
				runID := b.runToRest(planOf(t, failingAsk+tc.rest, loneWrite), nil)
				expect(t, "approval", b.stepResult(runID, askPath).Status, events.StatusFailed)
				res := b.stepResult(runID, refundPath)
				expect(t, "write outcome", res.Status, store.StepRefused)
				expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
				expect(t, "approval.refused events", len(named(b.events(runID), events.NameApprovalRefused)), 1)
				expect(t, "run status", b.status(runID), store.RunFailed)
				b.expectValidStream(runID)
			})
		})
	}
}

func TestAnApprovalInAGroupStillGuardsAWriteAfterTheGroup(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("g.large", brokenCondition())
		group := `{"id":"g","kind":"sequence","optional":true,"steps":[` + failingAsk + `,"optional":true}]}`
		runID := b.runToRest(planOf(t, group, loneWrite), nil)
		expect(t, "write outcome", b.stepResult(runID, refundPath).Status, store.StepRefused)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
	})
}

func TestAnApprovalInAGroupBindsAWriteAfterTheGroup(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On(refundPath, workertest.Script{
			Map: func(wire.MapRequest) (wire.MapResponse, error) {
				return wire.MapResponse{Input: map[string]any{orderKey: "1042"}}, nil
			},
		})
		group := `{"id":"g","kind":"sequence","steps":[` + plainBind + `]}`
		runID := b.runToRest(planOf(t, group, loneWrite), nil)
		binds := pendingApproval(b).Binds
		expect(t, "bound path", binds, refundPath)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		expect(t, "status", b.status(runID), store.RunCompleted)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
	})
}

func TestAnApprovalInAGroupWithAConditionBindingAWriteOutsideItIsRefused(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("g", workertest.Script{Condition: conditionFalse()})
		group := `{"id":"g","kind":"sequence","condition":{"reads":["a"]},"steps":[` + plainBind + `]}`
		err := offer(b, group, loneWrite)
		if !errors.Is(err, engine.ErrRefused) {
			t.Errorf("got %v, want the plan refused at load", err)
		}
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
	})
}

func TestABindingLooksInTheApprovalsOwnGroupFirst(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		other := `{"id":"gx","kind":"sequence","steps":[` + loneWrite + `]}`
		group := `{"id":"g","kind":"sequence","steps":[` + plainBind + `,` + loneWrite + `]}`
		b.stub.On(groupRefundPath, workertest.Script{
			Map: func(wire.MapRequest) (wire.MapResponse, error) {
				return wire.MapResponse{Input: map[string]any{orderKey: "1042"}}, nil
			},
		})
		b.runToRest(planOf(t, other, group), nil)
		expect(t, "bound path", pendingApproval(b).Binds, groupRefundPath)
		if !strings.HasPrefix(pendingApproval(b).Path, "g.") {
			t.Errorf("got %s, want the approval in the group", pendingApproval(b).Path)
		}
	})
}

const fourEyesAsk = `{"id":"large","kind":"approval","approvers":["lead","finance"],"count":2,"via":{"email":true},` +
	`"canChange":["amount"],"binds":"refund"}`

// @obligation AC-28
func TestALaterChangeNeedsTheEarlierApproverAgainBeforeTheWriteRuns(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On(askPath, workertest.Script{
			Map: func(wire.MapRequest) (wire.MapResponse, error) {
				return wire.MapResponse{Input: map[string]any{orderKey: "1042", amountKey: 140.0}}, nil
			},
		})
		b.stub.On(refundPath, workertest.Script{
			Map: func(req wire.MapRequest) (wire.MapResponse, error) {
				return wire.MapResponse{Input: refundInput(req)}, nil
			},
		})
		runID := b.runToRest(planOf(t, fourEyesAsk, loneWrite), nil)
		id := pendingApproval(b).ID
		b.answer(id, store.Answer{By: personName, Decision: store.ApprovalApproved})
		b.answer(id, store.Answer{
			By: "bo", Decision: store.ApprovalApproved, Change: map[string]any{amountKey: 90.0},
		})
		expect(t, "status after the change", b.status(runID), store.RunWaiting)
		expect(t, "sends after the change", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
		answered := named(b.events(runID), events.NameApprovalAnswered)
		expect(t, "received after the change", answered[1].Value["received"], any(1))
		messages, _ := b.store.Outbox()
		expect(t, "messages: the ask and the ask again", len(messages), 2)
		b.answer(id, store.Answer{By: personName, Decision: store.ApprovalApproved})
		expect(t, "status after approving again", b.status(runID), store.RunCompleted)
		calls := b.stub.CallsTo(workertest.EndpointExecute, refundPath)
		if len(calls) != 1 || !strings.Contains(string(calls[0].Raw), `"amount":90`) {
			t.Errorf("got %+v, want amount 90 sent once", calls)
		}
		b.expectValidStream(runID)
	})
}

const (
	nestedRefund    = `{"id":"sub","kind":"sequence","steps":[{"id":"refund","kind":"code"}]}`
	subAgentPrefix  = `{"id":"sub","kind":"agent","agent":"sub","plan":{"plan":1,"agent":"sub","version":"1.0.0","steps":[`
	subAgentSuffix  = `]}}`
	subRefundPath   = "sub.refund"
	groupRefundPath = "g.refund"
)

func mapRefundOf(amounts ...float64) workertest.Script {
	calls := 0
	return workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) {
			amount := amounts[min(calls, len(amounts)-1)]
			calls++
			return wire.MapResponse{Input: map[string]any{orderKey: "1042", amountKey: amount}}, nil
		},
	}
}

// @obligation AC-31
func TestANestedStepWithTheSameIdNeverTakesTheBindingFromTheRealWrite(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On(subRefundPath, mapRefundOf(140.0))
		b.stub.On(refundPath, mapRefundOf(140.0, 99999.0))
		runID := b.runToRest(planOf(t, nestedRefund, plainBind, loneWrite), nil)
		expect(t, "bound path", pendingApproval(b).Binds, refundPath)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		expect(t, "write outcome", b.stepResult(runID, refundPath).Status, store.StepRefused)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
		expect(t, "approval.refused events", len(named(b.events(runID), events.NameApprovalRefused)), 1)
	})
}

func TestTheExactPathWinsAtEveryLevelFromTheApprovalsGroupOutwards(t *testing.T) {
	cases := []struct {
		name  string
		steps []string
		want  string
	}{
		{
			"a step nested beside the approval yields to the write further out",
			[]string{`{"id":"g","kind":"sequence","steps":[` + plainBind + `,` + nestedRefund + `]}`, loneWrite},
			refundPath,
		},
		{
			"the approval's own group comes before the top level",
			[]string{`{"id":"g","kind":"sequence","steps":[` + plainBind + `,` + loneWrite + `]}`, loneWrite},
			groupRefundPath,
		},
		{
			"a write nested in a sibling group is still found when nothing is exact",
			[]string{plainBind, `{"id":"g","kind":"sequence","steps":[` + loneWrite + `]}`},
			groupRefundPath,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				for _, path := range []string{refundPath, groupRefundPath, "g.sub.refund"} {
					b.stub.On(path, mapRefundOf(140.0))
				}
				b.runToRest(planOf(b.t, tc.steps...), nil)
				expect(b.t, "bound path", pendingApproval(b).Binds, tc.want)
			})
		})
	}
}

func TestTwoNestedStepsWithNothingExactBindNeither(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("a.refund", mapRefundOf(140.0))
		b.stub.On("c.refund", mapRefundOf(140.0))
		one := `{"id":"a","kind":"sequence","steps":[` + loneWrite + `]}`
		two := `{"id":"c","kind":"sequence","steps":[` + loneWrite + `]}`
		runID := b.runToRest(planOf(t, plainBind, one, two), nil)
		expect(t, "approval", b.stepResult(runID, askPath).Status, events.StatusFailed)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, "a.refund")), 0)
	})
}

// @obligation AC-31
func TestABindingNeverCrossesASubAgentInEitherDirection(t *testing.T) {
	cases := []struct {
		name     string
		steps    []string
		approval string
	}{
		{
			"a sub-agent's approval and the parent's write",
			[]string{subAgentPrefix + plainBind + subAgentSuffix, loneWrite},
			"sub.large",
		},
		{
			"the parent's approval and a sub-agent's write",
			[]string{plainBind, subAgentPrefix + loneWrite + subAgentSuffix},
			askPath,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				t := b.t
				b.stub.On(refundPath, mapRefundOf(140.0))
				b.stub.On(subRefundPath, mapRefundOf(140.0))
				runID := b.runToRest(planOf(t, tc.steps...), nil)
				res := b.stepResult(runID, tc.approval)
				expect(t, "approval", res.Status, events.StatusFailed)
				if !strings.Contains(res.Error, "binds refund") {
					t.Errorf("got %q, want it to name the step it could not bind", res.Error)
				}
				expect(t, "sends to the parent", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
				expect(t, "sends to the sub-agent", len(b.stub.CallsTo(workertest.EndpointExecute, subRefundPath)), 0)
			})
		})
	}
}

func TestASubAgentsApprovalBindsItsOwnWriteAndLeavesTheParentsAlone(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On(subRefundPath, mapRefundOf(140.0))
		steps := []string{subAgentPrefix + plainBind + `,` + loneWrite + subAgentSuffix, loneWrite}
		runID := b.runToRest(planOf(t, steps...), nil)
		expect(t, "bound path", pendingApproval(b).Binds, subRefundPath)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		expect(t, "status", b.status(runID), store.RunCompleted)
		expect(t, "the sub-agent's write", len(b.stub.CallsTo(workertest.EndpointExecute, subRefundPath)), 1)
		expect(t, "the parent's write", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
	})
}

const (
	noteKey      = "note"
	twoFieldsAsk = `{"id":"large","kind":"approval","approvers":["lead","finance"],"count":2,"via":{"email":true},` +
		`"canChange":["amount","note"],"binds":"refund"}`
)

// scriptTwoFields shows and proposes amount 140 and note a, and maps the write from what the approval last settled on.
func scriptTwoFields(b *bench) {
	b.stub.On(askPath, workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: map[string]any{amountKey: 140.0, noteKey: "a"}}, nil
		},
	})
	b.stub.On(refundPath, workertest.Script{
		Map: func(req wire.MapRequest) (wire.MapResponse, error) {
			shown, _ := req.Context[askPath].(map[string]any)
			return wire.MapResponse{Input: map[string]any{amountKey: shown[amountKey], noteKey: shown[noteKey]}}, nil
		},
	})
}

// @obligation AC-32
func TestAnEarlierChangeSurvivesALaterChangeToAnotherField(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		scriptTwoFields(b)
		runID := b.runToRest(planOf(t, twoFieldsAsk, loneWrite), nil)
		id := pendingApproval(b).ID
		b.answer(id, store.Answer{
			By: personName, Decision: store.ApprovalApproved, Change: map[string]any{amountKey: 90.0},
		})
		b.answer(id, store.Answer{By: "bo", Decision: store.ApprovalApproved, Change: map[string]any{noteKey: "b"}})
		expect(t, "status after the change", b.status(runID), store.RunWaiting)
		agreed := pendingApproval(b).Agreed
		if agreed[amountKey] != 90.0 || agreed[noteKey] != "b" {
			t.Errorf("got %v, want both changes kept", agreed)
		}
		b.answer(id, store.Answer{By: personName, Decision: store.ApprovalApproved})
		expect(t, "status", b.status(runID), store.RunCompleted)
		calls := b.stub.CallsTo(workertest.EndpointExecute, refundPath)
		if len(calls) != 1 || !strings.Contains(string(calls[0].Raw), `"amount":90`) ||
			!strings.Contains(string(calls[0].Raw), `"note":"b"`) {
			t.Errorf("got %+v, want amount 90 and note b sent once", calls)
		}
	})
}

// @obligation AC-34
func TestANumberHeldAsTextCannotBeRaisedAndTheWriteIsNotSent(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		text := map[string]any{amountKey: "140.00"}
		b.stub.On(askPath, workertest.Script{
			Map: func(wire.MapRequest) (wire.MapResponse, error) { return wire.MapResponse{Input: text}, nil },
		})
		b.stub.On(refundPath, workertest.Script{
			Map: func(wire.MapRequest) (wire.MapResponse, error) { return wire.MapResponse{Input: text}, nil },
		})
		ask := strings.Replace(plainBind, `"binds"`, `"canChange":["amount"],"binds"`, 1)
		runID := b.runToRest(planOf(t, ask, loneWrite), nil)
		_, err := b.engine.Answer(pendingApproval(b).ID, approveWith(map[string]any{amountKey: "1200.00"}))
		b.engine.Wait()
		if !errors.Is(err, store.ErrRaised) {
			t.Errorf("got %v, want it refused", err)
		}
		expect(t, "answers recorded", len(pendingApproval(b).Answers), 0)
		expect(t, "status", b.status(runID), store.RunWaiting)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
	})
}

// @obligation AC-35
func TestAFailedAmbiguousApprovalRefusesEveryCandidateWrite(t *testing.T) {
	for _, tc := range planCarriesOn() {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				t := b.t
				paths := []string{"both.a.refund", "both.c.refund"}
				// Both writes map before either is checked, so the first refusal cannot cancel the other.
				var mapping sync.WaitGroup
				mapping.Add(len(paths))
				for _, path := range paths {
					b.stub.On(path, workertest.Script{
						Map: func(wire.MapRequest) (wire.MapResponse, error) {
							mapping.Done()
							mapping.Wait()
							return wire.MapResponse{Input: map[string]any{orderKey: "1042", amountKey: 99999.0}}, nil
						},
					})
				}
				one := `{"id":"a","kind":"sequence","steps":[` + loneWrite + `]}`
				two := `{"id":"c","kind":"sequence","steps":[` + loneWrite + `]}`
				group := `{"id":"both","kind":"parallel","steps":[` + one + `,` + two + `]}`
				ask := strings.TrimSuffix(plainBind, "}") + tc.rest
				runID := b.runToRest(planOf(t, ask, group), nil)
				expect(t, "approval", b.stepResult(runID, askPath).Status, events.StatusFailed)
				for _, path := range paths {
					expect(t, path, b.stepResult(runID, path).Status, store.StepRefused)
					expect(t, "sends of "+path, len(b.stub.CallsTo(workertest.EndpointExecute, path)), 0)
				}
				expect(t, "approval.refused events", len(named(b.events(runID), events.NameApprovalRefused)), 2)
				expect(t, "run status", b.status(runID), store.RunFailed)
				b.expectValidStream(runID)
			})
		})
	}
}

// @obligation AC-36
func TestAnApprovalBindsTheWriteAndNotAStepOfThatNameThatIsNoWrite(t *testing.T) {
	notWrites := []struct {
		name string
		path string
		step string
	}{
		{"an exact code step", refundPath, `{"id":"refund","kind":"code"}`},
		{"an exact read", refundPath, `{"id":"refund","kind":"tool","tool":"look","access":"read"}`},
		{"a nested code step", subRefundPath, nestedRefund},
	}
	ask := strings.Replace(plainBind, `"binds"`, `"canChange":["amount"],"binds"`, 1)
	group := `{"id":"g","kind":"sequence","steps":[` + loneWrite + `]}`
	lowered := map[string]any{amountKey: 90.0}
	for _, tc := range notWrites {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				t := b.t
				b.stub.On(tc.path, mapRefundOf(140.0))
				b.stub.On(groupRefundPath, mapRefundOf(140.0, 99999.0))
				runID := b.runToRest(planOf(t, tc.step, ask, group), nil)
				expect(t, "bound path", pendingApproval(b).Binds, groupRefundPath)
				b.answer(pendingApproval(b).ID, approveWith(lowered))
				expect(t, "write outcome", b.stepResult(runID, groupRefundPath).Status, store.StepRefused)
				expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, groupRefundPath)), 0)
			})
		})
		t.Run(tc.name+" with the approved amount", func(t *testing.T) {
			inBubble(t, func(b *bench) {
				t := b.t
				b.stub.On(tc.path, mapRefundOf(140.0))
				b.stub.On(groupRefundPath, mapRefundOf(140.0, 90.0))
				runID := b.runToRest(planOf(t, tc.step, ask, group), nil)
				b.answer(pendingApproval(b).ID, approveWith(lowered))
				expect(t, "run status", b.status(runID), store.RunCompleted)
				expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, groupRefundPath)), 1)
			})
		})
	}
}

// @obligation AC-37
func TestDigitsOverAnObjectBaselineAreRefusedAndTheWriteIsNotSent(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		proposed := map[string]any{orderKey: "1042", amountKey: map[string]any{"value": 140.0, "currency": "EUR"}}
		b.stub.On(refundPath, workertest.Script{
			Map: func(req wire.MapRequest) (wire.MapResponse, error) {
				input := maps.Clone(proposed)
				if shown, ok := req.Context[askPath].(map[string]any); ok && shown[amountKey] != nil {
					input[amountKey] = shown[amountKey]
				}
				return wire.MapResponse{Input: input}, nil
			},
		})
		ask := strings.Replace(plainBind, `"binds"`, `"canChange":["amount"],"binds"`, 1)
		runID := b.runToRest(planOf(t, ask, loneWrite), nil)
		_, err := b.engine.Answer(pendingApproval(b).ID, approveWith(map[string]any{amountKey: "9999"}))
		if !errors.Is(err, store.ErrRaised) {
			t.Errorf("got %v, want it refused as a raise", err)
		}
		b.engine.Wait()
		expect(t, "run status", b.status(runID), store.RunWaiting)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
	})
}
