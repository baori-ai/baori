package door_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
)

const (
	plantedKey  = "live_planted-mollie-key-value"
	statusField = "status"
	paymentID   = "tr_1"
	perHour     = "hour"
)

// stated is a Mollie that answers each read with a payment in one status, or fails every read naming a planted key.
type stated struct {
	status string
	reads  int
	down   bool
}

func (s *stated) fetch(_ context.Context, route entries.Route, input any) (any, error) {
	s.reads++
	if s.down || route.Signing.Fetch != "get-payment" {
		return nil, errors.New("mollie refused " + plantedKey)
	}
	fields, _ := input.(map[string]any)
	id, _ := fields["id"].(string)
	return map[string]any{"id": id, statusField: s.status, "amountRefunded": map[string]any{"value": "0.00"}}, nil
}

func statedDelivery(body string) door.Delivery {
	delivery := mollieDelivery(body, formKind)
	delivery.Route.Signing.State = []string{statusField, "amountRefunded.value"}
	return delivery
}

func confirmed(d *door.Door, delivery door.Delivery) door.Received {
	return d.Confirm(context.Background(), delivery, d.Receive(delivery))
}

func TestTD01M7MF8XB2AC9AHintNoticeIsKeyedOnTheFetchedStateOfItsItem(t *testing.T) {
	mollie := &stated{status: "open"}
	d := newDoor(t, false)
	d.Fetch = mollie.fetch
	open := confirmed(d, statedDelivery("id=tr_1"))
	mollie.status = "paid"
	paid := confirmed(d, statedDelivery("id=tr_1"))
	if open.DeliveryID != "tr_1:open:0.00" || paid.DeliveryID != "tr_1:paid:0.00" ||
		string(paid.RepeatBody([]byte("id=tr_1"))) != paid.DeliveryID {
		t.Fatalf("a notice before and after the payment was paid is keyed %q and %q", open.DeliveryID, paid.DeliveryID)
	}
	if text := inputText(t, paid); text != `{"id":"tr_1"}` {
		t.Fatalf("the run input is %s, want only the payment id", text)
	}
	plain := newDoor(t, false)
	if got := confirmed(plain, statedDelivery("id=tr_1")); got.DeliveryID != paymentID {
		t.Errorf("a guard that reaches no sender keys the notice %q, want its id alone", got.DeliveryID)
	}
	unstated := mollieDelivery("id=tr_1", formKind)
	if got := confirmed(d, unstated); got.DeliveryID != paymentID || mollie.reads != 2 {
		t.Errorf("a hint route naming no state was keyed %q after %d reads", got.DeliveryID, mollie.reads)
	}
}

func TestTD01M7MF8XB2AC10AFailedFetchAnswersARetryable503NamingNoKey(t *testing.T) {
	d := newDoor(t, false)
	d.Fetch = (&stated{down: true}).fetch
	got := confirmed(d, statedDelivery("id=tr_1"))
	if got.Status != http.StatusServiceUnavailable || got.Sentence != door.FetchFailed ||
		strings.Contains(got.Sentence+got.Reason, plantedKey) {
		t.Fatalf("a notice whose read failed gave %+v", got)
	}
}

func TestTD01M7MF8XB2AC11UnverifiedNoticesOverTheConnectionLimitAreRefusedBeforeAnyRead(t *testing.T) {
	mollie := &stated{status: "paid"}
	d := newDoor(t, false)
	d.Fetch = mollie.fetch
	limited := statedDelivery("id=tr_1")
	limited.Route.RateLimit = &entries.RateLimit{Count: 2, Per: perHour}
	for range 2 {
		if got := d.Confirm(context.Background(), limited, door.Received{DeliveryID: paymentID}); !got.Passed() {
			t.Fatalf("a notice within the limit was refused: %+v", got)
		}
	}
	over := d.Confirm(context.Background(), limited, door.Received{DeliveryID: paymentID})
	if over.Status != http.StatusTooManyRequests || mollie.reads != 2 {
		t.Fatalf("a notice over the limit gave %+v after %d reads, want 429 before any read", over, mollie.reads)
	}
}
