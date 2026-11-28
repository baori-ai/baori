package signing_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/signing"
)

const deliverySecret = "synthetic-delivery-secret"

func delivered(secret string, sentAt time.Time, body []byte) http.Header {
	stamp := signing.Stamp(sentAt)
	header := http.Header{}
	header.Set(signing.DeliveryIDHeader, "dlv_synthetic")
	header.Set(signing.DeliveryTimestampHeader, stamp)
	header.Set(signing.DeliverySignatureHeader, signing.Sign(secret, stamp, body))
	return header
}

func receive(header http.Header, body []byte, now time.Time) error {
	return signing.Verify(signing.Request{
		Scheme: signing.SchemeHMAC, Secret: deliverySecret, Header: header, Body: body, Now: now,
		Headers: signing.DeliveryHeaders(),
	})
}

func TestAC1SignMakesWhatVerifyChecksWithinTheWindowOnly(t *testing.T) {
	body := []byte(`{"version":1,"runId":"run_a","status":"completed"}`)
	sentAt := time.Unix(1_800_000_000, 0)
	header := delivered(deliverySecret, sentAt, body)
	if err := receive(header, body, sentAt.Add(299*time.Second)); err != nil {
		t.Fatalf("a delivery 299 s old was refused: %v", err)
	}
	if err := receive(header, body, sentAt.Add(301*time.Second)); err == nil {
		t.Fatal("a delivery 301 s old verified")
	}
	if err := receive(header, append([]byte(" "), body...), sentAt); err == nil {
		t.Fatal("a changed body verified")
	}
	if err := receive(delivered("another-secret", sentAt, body), body, sentAt); err == nil {
		t.Fatal("a delivery signed with another secret verified")
	}
}

func TestAC1EveryAttemptIsSignedAfreshWithItsOwnTimestamp(t *testing.T) {
	body := []byte(`{"version":1}`)
	first := time.Unix(1_800_000_000, 0)
	retry := first.Add(5 * time.Minute)
	one, two := delivered(deliverySecret, first, body), delivered(deliverySecret, retry, body)
	if one.Get(signing.DeliverySignatureHeader) == two.Get(signing.DeliverySignatureHeader) ||
		one.Get(signing.DeliveryTimestampHeader) == two.Get(signing.DeliveryTimestampHeader) {
		t.Fatal("two attempts carried the same timestamp or signature")
	}
	if one.Get(signing.DeliveryIDHeader) != two.Get(signing.DeliveryIDHeader) {
		t.Fatal("the delivery id changed between attempts")
	}
	if err := receive(two, body, retry.Add(time.Minute)); err != nil {
		t.Fatalf("the retry did not verify: %v", err)
	}
	if signing.DeliverySignatureHeader != "Baori-Signature" || signing.DeliveryTimestampHeader != "Baori-Timestamp" ||
		signing.DeliveryIDHeader != "Baori-Delivery" || signing.Stamp(first) != "1800000000" {
		t.Fatal("the delivery header names or the timestamp form changed")
	}
}
