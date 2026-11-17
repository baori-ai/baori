package door_test

import (
	"strings"
	"sync/atomic"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const wooModified = `"date_modified_gmt":"2026-11-17T09:00:00"`

// wooKeyed is the WooCommerce route as the package now declares it: keyed on the resource id, the topic and
// date_modified_gmt, for the delivery and for each event.
func wooKeyed() string {
	return strings.ReplaceAll(wooRoute, `{"header":"X-WC-Webhook-Delivery-ID"}`,
		`{"field":"id","header":"X-WC-Webhook-Topic","with":"date_modified_gmt"}`)
}

func wooOrderOf(id, status string, modified bool) string {
	body := `{"id":` + id + `,"status":"` + status + `","date_modified":"2026-11-17T10:00:00"`
	if modified {
		body += "," + wooModified
	}
	return body + "}"
}

func keyedWoo(t *testing.T, body, topic string) door.Delivery {
	t.Helper()
	sent := wooSent{body: body, signature: wooSigned(body, wooSignWith), topic: topic, delivery: wooDelivery}
	delivery := sent.delivered(t)
	table, err := entries.Parse([]byte(wooKeyed()))
	if err != nil {
		t.Fatal(err)
	}
	delivery.Route = table.Routes[0]
	return delivery
}

func wooRepeat(t *testing.T, delivery door.Delivery) door.RepeatKey {
	t.Helper()
	got := newDoor(t, false).Receive(delivery)
	if !got.Passed() {
		t.Fatalf("a signed delivery was refused: %+v", got)
	}
	return door.DeliveryRepeat(delivery.Route, door.Repeatable{
		Key: got.DeliveryID, Body: got.RepeatBody(delivery.Body), Now: delivery.Now,
	})
}

func TestTD01M7MG1TA2AC15TwoOrdersInOneSecondSharingADeliveryIDAreTwoKeys(t *testing.T) {
	first := wooRepeat(t, keyedWoo(t, wooOrderOf("727", "processing", true), "order.created"))
	second := wooRepeat(t, keyedWoo(t, wooOrderOf("728", "processing", true), "order.created"))
	if first.Key != "727:order.created:2026-11-17T09:00:00" || second.Key == first.Key {
		t.Fatalf("two orders in one second are keyed %q and %q", first.Key, second.Key)
	}
	table, _ := entries.Parse([]byte(wooKeyed()))
	plan := newDoor(t, false).ReceiveEvents(keyedWoo(t, wooOrderOf("728", "processing", true), "order.created"),
		table.Routes)
	if len(plan.Runs) != 1 || plan.Runs[0].ID != "728:order.created:2026-11-17T09:00:00" {
		t.Fatalf("an order.created event of order 728 is planned %+v", plan.Runs)
	}
}

func TestTD01M7MG1TA2AC16ATopicWithoutDateModifiedFallsBackAndTwoEditsInOneSecondCollapse(t *testing.T) {
	fallbacks := map[string]string{"order.deleted": "727:order.deleted", "order.restored": "727:order.restored"}
	for topic, want := range fallbacks {
		if got := wooRepeat(t, keyedWoo(t, `{"id":727}`, topic)); got.Key != want {
			t.Errorf("an %s delivery with no date_modified_gmt is keyed %q, want the fallback %q", topic, got.Key, want)
		}
	}
	repeats := door.NewRepeats(memory.New())
	var started atomic.Int64
	for _, status := range []string{"processing", "on-hold"} {
		key := wooRepeat(t, keyedWoo(t, wooOrderOf("727", status, true), "order.updated"))
		if _, err := repeats.Once(key, counting(&started)); err != nil {
			t.Fatalf("an edit in the same second was refused: %v", err)
		}
	}
	if started.Load() != 1 {
		t.Fatalf("two edits of one order in one second started %d runs, want them collapsed into one", started.Load())
	}
}
