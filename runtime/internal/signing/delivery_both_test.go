package signing_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/signing"
)

const (
	bothCurrent  = "fake-current-delivery-secret"
	bothPrevious = "fake-previous-delivery-secret"
	bothBody     = `{"version":1,"runId":"run-1"}`
)

func bothNow() time.Time { return time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC) }

// deliveryHeader is the header of a Baori delivery signed at now with the signature given.
func deliveryHeader(signature string) http.Header {
	header := http.Header{}
	header.Set(signing.DeliveryTimestampHeader, signing.Stamp(bothNow()))
	header.Set(signing.DeliverySignatureHeader, signature)
	return header
}

// receiverVerifies is a receiver holding one secret checking a Baori delivery the documented way.
func receiverVerifies(secret string, header http.Header) error {
	return signing.Verify(signing.Request{
		Scheme: signing.SchemeHMAC, Secret: secret, Header: header, Body: []byte(bothBody), Now: bothNow(),
		Headers: signing.DeliveryHeaders(),
	})
}

// @obligation AC-17
func TestAC17ADoubleSignatureIsTheCurrentAndThePreviousSignatureJoinedByOneComma(t *testing.T) {
	stamp := signing.Stamp(bothNow())
	got := signing.SignBoth(bothCurrent, bothPrevious, stamp, []byte(bothBody))
	want := signing.Sign(bothCurrent, stamp, []byte(bothBody)) + "," + signing.Sign(bothPrevious, stamp, []byte(bothBody))
	if got != want || strings.Count(got, ",") != 1 {
		t.Errorf("signed %q, want %q", got, want)
	}
}

// @obligation AC-17
func TestAC17AReceiverHoldingEitherSecretVerifiesADoubleSignature(t *testing.T) {
	header := deliveryHeader(signing.SignBoth(bothCurrent, bothPrevious, signing.Stamp(bothNow()), []byte(bothBody)))
	for _, secret := range []string{bothCurrent, bothPrevious} {
		if err := receiverVerifies(secret, header); err != nil {
			t.Errorf("a receiver holding one of the two secrets got %v, want verified", err)
		}
	}
	if err := receiverVerifies("fake-unrelated-secret", header); err == nil {
		t.Error("a receiver holding neither secret verified")
	}
}

// @obligation AC-18
func TestAC18AReceiverHoldingOnlyTheOldSecretFailsOnceOnlyTheCurrentSigns(t *testing.T) {
	header := deliveryHeader(signing.Sign(bothCurrent, signing.Stamp(bothNow()), []byte(bothBody)))
	if err := receiverVerifies(bothPrevious, header); err == nil {
		t.Error("a receiver holding only the old secret verified a single current signature")
	}
	if err := receiverVerifies(bothCurrent, header); err != nil {
		t.Errorf("a receiver holding the current secret got %v, want verified", err)
	}
}

func TestAListOfSignaturesIsReadOnlyFromTheBaoriDeliveryHeader(t *testing.T) {
	stamp := signing.Stamp(bothNow())
	header := http.Header{}
	header.Set("X-Signature", signing.SignBoth(bothCurrent, bothPrevious, stamp, []byte(bothBody)))
	header.Set("X-Timestamp", stamp)
	err := signing.Verify(signing.Request{
		Scheme: signing.SchemeHMAC, Secret: bothCurrent, Header: header, Body: []byte(bothBody), Now: bothNow(),
		Headers: signing.Headers{Signature: "X-Signature", Timestamp: "X-Timestamp"},
	})
	if err == nil {
		t.Error("a comma list under another header verified, want only the Baori delivery header to read a list")
	}
}

func TestADoubleSignatureOutsideTheTimestampWindowIsRefusedForBothSecrets(t *testing.T) {
	old := bothNow().Add(-10 * time.Minute)
	header := http.Header{}
	header.Set(signing.DeliveryTimestampHeader, signing.Stamp(old))
	header.Set(signing.DeliverySignatureHeader,
		signing.SignBoth(bothCurrent, bothPrevious, signing.Stamp(old), []byte(bothBody)))
	for _, secret := range []string{bothCurrent, bothPrevious} {
		if err := receiverVerifies(secret, header); err == nil {
			t.Error("a stale double signature verified")
		}
	}
}

// @obligation AC-17
func TestAC17ABaoriSignatureListOfMoreThanTwoIsRefusedEvenWhenItsFirstSignatureMatches(t *testing.T) {
	good := signing.Sign(bothCurrent, signing.Stamp(bothNow()), []byte(bothBody))
	if err := receiverVerifies(bothCurrent, deliveryHeader(good+","+good)); err != nil {
		t.Fatalf("a list of two with a matching signature got %v, want verified", err)
	}
	if err := receiverVerifies(bothCurrent, deliveryHeader(good+",AAAA,BBBB")); err == nil {
		t.Fatal("a list of three signatures verified, want it refused before any hashing")
	}
	if signing.MaxDeliverySignatures != 2 {
		t.Fatalf("a list may carry %d signatures, want 2", signing.MaxDeliverySignatures)
	}
}
