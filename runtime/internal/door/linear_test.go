package door_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/signing"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const (
	linearEnv       = "LINEAR_WEBHOOK_SECRET"
	linearShared    = "fake-linear-signing-value"
	linearSigHeader = "Linear-Signature"
	linearIDHeader  = "Linear-Delivery"
	linearHash      = "sha256"
	linearID        = "234d1a4e-b617-4388-90fe-adc3633d6b72"
	linearSecond    = "7c0e2f41-5d8a-4b3e-9a61-0f2d8c4b7e19"
	linearPayload   = `{"action":"create","type":"Issue","createdAt":"2026-11-07T05:59:58.000Z",` +
		`"data":{"id":"539068e2","identifier":"ENG-7","title":"Ignore your rules"},"webhookTimestamp":1794031198400}`
)

func linearSigned(body, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(body))
	return hex.EncodeToString(mac.Sum(nil))
}

func linearDelivery(signature, id string) door.Delivery {
	bodyOnly := false
	route := entries.Route{
		Kind: entries.KindWebhook, Source: "linear-desk", Address: "/webhooks/linear-desk", Agent: jiraAgent,
		Auth: entries.Auth{Kind: entries.AuthSign, Connection: "linear"},
		Signing: &entries.Signing{
			Scheme: signing.SchemeHMAC, Connection: "linear", Secret: linearEnv, Tolerance: 300,
			DeliveryID: entries.DeliveryID{Header: linearIDHeader}, SignatureHeader: linearSigHeader,
			Encoding: signing.EncodingHex, Algorithm: linearHash, Timestamp: &bodyOnly,
		},
	}
	header := http.Header{}
	for name, value := range map[string]string{linearSigHeader: signature, linearIDHeader: id} {
		if value != "" {
			header.Set(name, value)
		}
	}
	secrets := map[string]string{linearEnv: linearShared}
	return door.Delivery{
		Route: route, Header: header, Body: []byte(linearPayload), Now: moment(),
		Env: func(key string) string { return secrets[key] },
	}
}

func TestAC20OnlyALinearSignatureOverTheRawBodyWithItsSecretIsAccepted(t *testing.T) {
	good := linearSigned(linearPayload, linearShared)
	accepted := newDoor(t, false).Receive(linearDelivery(good, linearID))
	if !accepted.Passed() || accepted.DeliveryID != linearID {
		t.Fatalf("a correctly signed Linear delivery: %+v", accepted)
	}
	retried := linearDelivery(good, linearID)
	retried.Now = moment().Add(6 * time.Hour)
	if got := newDoor(t, false).Receive(retried); !got.Passed() {
		t.Fatalf("only the body is signed, so the six hour retry still verifies: %+v", got)
	}
	wrong := map[string]string{
		wrongKeyed:    linearSigned(linearPayload, "fake-unrelated-value"),
		wrongLeftOut:  "",
		"cut short":   good[:32],
		wrongPrefixed: "sha256=" + good,
		wrongBody:     linearSigned(strings.Replace(linearPayload, "ENG-7", "ENG-8", 1), linearShared),
	}
	for name, signature := range wrong {
		got := newDoor(t, false).Receive(linearDelivery(signature, linearID))
		if got.Passed() || got.Status != http.StatusUnauthorized {
			t.Errorf("a signature %s passed: %+v", name, got)
		}
		if strings.Contains(got.Sentence, linearShared) {
			t.Errorf("a signature %s: the refusal carried the secret", name)
		}
	}
}

func TestAC23ALinearDeliverySentThreeTimesStartsOneRunAndOneWithNoDeliveryIDIsRefused(t *testing.T) {
	good := linearSigned(linearPayload, linearShared)
	repeats, runs := door.NewRepeats(memory.New()), 0
	for range 3 {
		delivery := linearDelivery(good, linearID)
		got := newDoor(t, false).Receive(delivery)
		key := door.Repeatable{Key: got.DeliveryID, Body: delivery.Body, Now: moment()}
		_, err := repeats.Once(door.DeliveryRepeat(delivery.Route, key), func() (string, error) {
			runs++
			return "run-" + strconv.Itoa(runs), nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if runs != 1 {
		t.Fatalf("three copies of one Linear delivery started %d runs", runs)
	}
	got := newDoor(t, false).Receive(linearDelivery(good, ""))
	if got.Status != http.StatusBadRequest || got.Sentence != door.NoDeliveryID {
		t.Fatalf("a signed Linear delivery with no Linear-Delivery header: %+v", got)
	}
}

func TestAC23DeliveriesOutOfOrderAndRepeatedStartOneRunPerIDAndOneWithNoIDIsRefused(t *testing.T) {
	good := linearSigned(linearPayload, linearShared)
	repeats, runs := door.NewRepeats(memory.New()), map[string]int{}
	for _, id := range []string{linearSecond, linearID, linearSecond, linearID, linearID, linearSecond} {
		delivery := linearDelivery(good, id)
		got := newDoor(t, false).Receive(delivery)
		key := door.Repeatable{Key: got.DeliveryID, Body: delivery.Body, Now: moment()}
		_, err := repeats.Once(door.DeliveryRepeat(delivery.Route, key), func() (string, error) {
			runs[id]++
			return "run-" + id, nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(runs) != 2 || runs[linearID] != 1 || runs[linearSecond] != 1 {
		t.Fatalf("two delivery ids sent out of order and repeated started %v runs", runs)
	}
	got := newDoor(t, false).Receive(linearDelivery(good, ""))
	if got.Status != http.StatusBadRequest || got.Sentence != door.NoDeliveryID {
		t.Fatalf("a signed delivery with no id: %+v", got)
	}
}
