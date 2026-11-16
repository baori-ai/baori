package door_test

import (
	"crypto"
	"crypto/hmac"
	"encoding/hex"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/signing"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const (
	intercomEnv    = "INTERCOM_CLIENT_SECRET"
	intercomSecret = "fake-intercom-client-secret"
	intercomBody   = `{"type":"notification_event","id":"notif_001","topic":"conversation.user.created",` +
		`"created_at":1794700000,"data":{"item":{"type":"conversation","id":"215470"}}}`
)

func intercomRoute() entries.Route {
	unstamped := false
	return entries.Route{
		Kind: entries.KindWebhook, Source: "intercom-desk", Address: "/webhooks/intercom-desk", Agent: "triage",
		Auth: entries.Auth{Kind: entries.AuthSign, Connection: "intercom"},
		Signing: &entries.Signing{
			Scheme: signing.SchemeHMAC, Connection: "intercom", Secret: intercomEnv, Tolerance: 300,
			DeliveryID: entries.DeliveryID{Field: "id"}, SignatureHeader: "X-Hub-Signature", Encoding: signing.EncodingHex,
			Algorithm: signing.AlgorithmSHA1, Prefix: "sha1=", Timestamp: &unstamped,
		},
	}
}

func intercomSigned(body, secret string) string {
	mac := hmac.New(crypto.SHA1.New, []byte(secret))
	mac.Write([]byte(body))
	return "sha1=" + hex.EncodeToString(mac.Sum(nil))
}

func intercomDelivery(body, signature string) door.Delivery {
	header := http.Header{}
	if signature != "" {
		header.Set("X-Hub-Signature", signature)
	}
	return door.Delivery{
		Route: intercomRoute(), Header: header, Body: []byte(body), Now: moment(),
		Env: func(key string) string {
			if key == intercomEnv {
				return intercomSecret
			}
			return ""
		},
	}
}

func TestAC20OnlyAValidIntercomSignatureIsAcceptedAndNoClockRefusesIt(t *testing.T) {
	valid := intercomDelivery(intercomBody, intercomSigned(intercomBody, intercomSecret))
	if got := newDoor(t, false).Receive(valid); !got.Passed() || got.DeliveryID != "notif_001" {
		t.Fatalf("a valid delivery: %+v", got)
	}
	later := valid
	later.Now = moment().Add(48 * time.Hour)
	if got := newDoor(t, false).Receive(later); !got.Passed() {
		t.Fatalf("Intercom signs no timestamp, so a late delivery still verifies: %+v", got)
	}
	for name, signature := range map[string]string{
		"other":   intercomSigned(intercomBody, "fake-other-secret"),
		"missing": "",
		"sha256":  "sha256=" + intercomSigned(intercomBody, intercomSecret)[5:],
	} {
		got := newDoor(t, false).Receive(intercomDelivery(intercomBody, signature))
		if got.Passed() || got.Status != http.StatusUnauthorized {
			t.Errorf("a %s signature: %+v", name, got)
		}
	}
}

func TestAC23AnIntercomNotificationResentStartsOneRunAndOneWithNoIDIsRefused(t *testing.T) {
	route := intercomRoute()
	repeats, started := door.NewRepeats(memory.New()), 0
	start := func() (string, error) { started++; return "run-" + strconv.Itoa(started), nil }
	for range 3 {
		got := newDoor(t, false).Receive(intercomDelivery(intercomBody, intercomSigned(intercomBody, intercomSecret)))
		call := door.Repeatable{Key: got.DeliveryID, Body: []byte(intercomBody), Now: moment()}
		if _, err := repeats.Once(door.DeliveryRepeat(route, call), start); err != nil {
			t.Fatal(err)
		}
	}
	if started != 1 {
		t.Fatalf("a resent notification started %d runs", started)
	}
	bare := `{"topic":"conversation.user.created","data":{"item":{}}}`
	got := newDoor(t, false).Receive(intercomDelivery(bare, intercomSigned(bare, intercomSecret)))
	if got.Status != http.StatusBadRequest || got.Sentence != door.NoDeliveryID {
		t.Fatalf("a signed delivery with no id: %+v", got)
	}
}
