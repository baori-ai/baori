package engine_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/bind"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	eventAsk = `{"id":"large","kind":"approval","approvers":["lead"],"via":{"email":true},"binds":"refund",` +
		`"canChange":["subject","start.dateTime","end.dateTime"],` +
		`"changeKinds":{"subject":"text","start.dateTime":"start","end.dateTime":"end"}}`
	eventStart   = "2026-11-24T10:00:00"
	eventEnd     = "2026-11-24T11:00:00"
	dateTimeKey  = "dateTime"
	startKey     = "start"
	endKey       = "end"
	attendeesKey = "attendees"
	startName    = startKey + "." + dateTimeKey
	endName      = endKey + "." + dateTimeKey
)

func eventInput() map[string]any {
	return map[string]any{
		subjectKey:   "Follow-up",
		startKey:     map[string]any{dateTimeKey: eventStart, "timeZone": "Europe/Amsterdam"},
		endKey:       map[string]any{dateTimeKey: eventEnd, "timeZone": "Europe/Amsterdam"},
		attendeesKey: []any{map[string]any{"emailAddress": map[string]any{"address": "ana@example.com"}}},
	}
}

// fromApproval maps the event the way an agent does: from the approval's output, which carries the agreed change laid
// over what it showed, once the approval has answered.
func fromApproval(req wire.MapRequest) map[string]any {
	shown, answered := req.Context[askPath].(map[string]any)
	if !answered {
		return eventInput()
	}
	return map[string]any{
		subjectKey: shown[subjectKey], startKey: shown[startKey], endKey: shown[endKey],
		attendeesKey: shown[attendeesKey],
	}
}

// sentInputs scripts the approval to show the event and the bound write to map it from the approval, and records
// every input the write is sent.
func sentInputs(b *bench) func() []map[string]any {
	var mu sync.Mutex
	sent := []map[string]any{}
	b.stub.On(askPath, workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) { return wire.MapResponse{Input: eventInput()}, nil },
	})
	b.stub.On(refundPath, workertest.Script{
		Map: func(req wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: fromApproval(req)}, nil
		},
		Execute: func(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			mu.Lock()
			defer mu.Unlock()
			input, _ := req.Input.(map[string]any)
			sent = append(sent, input)
			return wire.ExecuteResponse{Output: map[string]any{"id": "event-1"}}, nil
		},
	})
	return func() []map[string]any {
		mu.Lock()
		defer mu.Unlock()
		return sent
	}
}

// TestAnApprovalCarriesItsChangeKindsAndMovesOnlyTheNamedLeaves proves AC-9, AC-4 and AC-10 through the engine: the
// plan's changeKinds reach the approval, a change leaving the end before the start is refused and nothing is sent,
// and an admitted change at start.dateTime and end.dateTime reaches the write with every sibling unchanged.
//
// @obligation AC-9 AC-4 AC-10
func TestAnApprovalCarriesItsChangeKindsAndMovesOnlyTheNamedLeaves(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		sent := sentInputs(b)
		b.runToRest(planOf(t, eventAsk, loneWrite), nil)
		approval := pendingApproval(b)
		want := map[string]string{subjectKey: bind.KindText, startName: bind.KindStart, endName: bind.KindEnd}
		if !reflect.DeepEqual(approval.ChangeKinds, want) {
			t.Fatalf("got change kinds %v, want %v", approval.ChangeKinds, want)
		}
		backwards := approveWith(map[string]any{startName: "2026-11-24T12:00:00"})
		if _, err := b.engine.Answer(approval.ID, backwards); !errors.Is(err, store.ErrRaised) ||
			!strings.Contains(err.Error(), "the end must be after the start") {
			t.Fatalf("got %v, want the end-after-start refusal", err)
		}
		expect(t, "sends after a refused change", len(sent()), 0)
		b.answer(approval.ID, approveWith(map[string]any{
			startName: "2026-11-25T14:00:00", endName: "2026-11-25T15:00:00",
		}))
		if got := sent(); len(got) != 1 || !movedOnly(got[0]) {
			t.Errorf("got %v, want one send with only the start and end times moved", got)
		}
	})
}

func movedOnly(input map[string]any) bool {
	want := eventInput()
	want[startKey].(map[string]any)[dateTimeKey] = "2026-11-25T14:00:00"
	want[endKey].(map[string]any)[dateTimeKey] = "2026-11-25T15:00:00"
	return reflect.DeepEqual(input, want)
}
