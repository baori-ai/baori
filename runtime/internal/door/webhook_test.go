package door_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"reflect"
	"strconv"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

const (
	stripeValue  = "fake-stripe-signing-value"
	stripeSource = "stripe"
	stripeEnv    = "STRIPE_WEBHOOK_SECRET"
)

func stripeRoute() entries.Route {
	return entries.Route{
		Kind: entries.KindWebhook, Source: stripeSource, Address: "/webhooks/stripe", Agent: "refund",
		Auth:      entries.Auth{Kind: entries.AuthSign, Connection: "payments"},
		RateLimit: &entries.RateLimit{Count: 1, Per: perMinute},
		Signing: &entries.Signing{
			Scheme: signing.SchemeStripe, Connection: "payments", Secret: stripeEnv, Tolerance: 300,
			DeliveryID: entries.DeliveryID{Field: "id"},
		},
	}
}

func stripeDelivery(body string) door.Delivery {
	stamp := strconv.FormatInt(moment().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(stripeValue))
	mac.Write([]byte(stamp + "." + body))
	header := http.Header{}
	header.Set("Stripe-Signature", "t="+stamp+",v1="+hex.EncodeToString(mac.Sum(nil)))
	return door.Delivery{
		Route: stripeRoute(), Header: header, Body: []byte(body), Now: moment(),
		Env: func(key string) string {
			if key == stripeEnv {
				return stripeValue
			}
			return ""
		},
	}
}

func TestAC2AC30AVerifiedStripeDeliveryReadsItsIDFromItsFieldAndRunsAsTheWebhook(t *testing.T) {
	d := newDoor(t, false)
	got := d.Receive(stripeDelivery(`{"id":"evt_fake_1","amount":5}`))
	if !got.Passed() || got.DeliveryID != "evt_fake_1" {
		t.Fatalf("got %+v", got)
	}
	numbered := newDoor(t, false).Receive(stripeDelivery(`{"id":42}`))
	if numbered.DeliveryID != "42" {
		t.Errorf("a numeric id read as %q", numbered.DeliveryID)
	}
	want := events.Actor{Kind: events.ActorSystem, Name: "webhook:stripe"}
	if door.WebhookActor(stripeRoute()) != want {
		t.Errorf("got %+v", door.WebhookActor(stripeRoute()))
	}
}

func TestAC16OnlyAVerifiedDeliverySpendsTheSourcesTokenAndTheNextWaits(t *testing.T) {
	d := newDoor(t, false)
	forged := stripeDelivery(`{"id":"evt_1"}`)
	forged.Body = []byte(`{"id":"evt_2"}`)
	for range 3 {
		if got := d.Receive(forged); got.Status != http.StatusUnauthorized || got.Reason != "signature not verified" {
			t.Fatalf("got %+v", got)
		}
	}
	if got := d.Receive(stripeDelivery(`{"id":"evt_1"}`)); !got.Passed() {
		t.Fatalf("the signed delivery was refused after forgeries: %+v", got)
	}
	over := d.Receive(stripeDelivery(`{"id":"evt_3"}`))
	if over.Status != http.StatusTooManyRequests || over.RetrySeconds() != 60 {
		t.Errorf("got %+v, want 429 retrying in 60 seconds", over)
	}
}

func TestAC21AC13AnIDThatIsNeitherTextNorANumberIsMissingAndABodyNotJSONIs422(t *testing.T) {
	d := newDoor(t, false)
	if got := d.Receive(stripeDelivery(`{"id":{"x":1}}`)); got.Sentence != door.NoDeliveryID {
		t.Errorf("got %+v", got)
	}
	if got := newDoor(t, false).Receive(stripeDelivery(`{"id":1} trailing`)); got.Sentence != door.NotJSON {
		t.Errorf("got %+v", got)
	}
}

func TestAC22AnUnsetSecretIsRefusedNamingItsKey(t *testing.T) {
	delivery := stripeDelivery(`{"id":"evt_1"}`)
	delivery.Env = func(string) string { return "" }
	got := newDoor(t, false).Receive(delivery)
	if got.Status != http.StatusServiceUnavailable || got.Sentence != door.Unset(stripeEnv) {
		t.Errorf("got %+v", got)
	}
}

func TestAnArrayBodyOnARouteThatIsNotHubSpotIsReadAsBefore(t *testing.T) {
	stamp := strconv.FormatInt(moment().Unix(), 10)
	body := `[{"id":"a"},{"id":"b"}]`
	mac := hmac.New(sha256.New, []byte(stripeValue))
	mac.Write([]byte(stamp + body))
	header := http.Header{}
	header.Set(signing.DefaultTimestampHeader, stamp)
	header.Set(signing.DefaultSignatureHeader, base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	header.Set("X-Delivery", "delivery-7")
	delivery := stripeDelivery(body)
	delivery.Header, delivery.Route.Signing.Scheme = header, signing.SchemeHMAC
	delivery.Route.Signing.DeliveryID = entries.DeliveryID{Header: "X-Delivery"}
	got := newDoor(t, false).Receive(delivery)
	want := []any{map[string]any{"id": "a"}, map[string]any{"id": "b"}}
	if !got.Passed() || got.DeliveryID != "delivery-7" || !reflect.DeepEqual(got.Input, want) {
		t.Errorf("a header id route read an array as %+v", got)
	}
	if got := newDoor(t, false).Receive(stripeDelivery(body)); got.Sentence != door.NoDeliveryID {
		t.Errorf("a field id route read an array as %+v", got)
	}
}
