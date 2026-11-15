package door_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

const (
	hubSpotValue   = "fake-hubspot-client-secret"
	hubSpotEnv     = "HUBSPOT_CLIENT_SECRET"
	hubSpotPublic  = "https://guard.example.com"
	hubSpotPath    = "/webhooks/hubspot-leads"
	hubSpotAccount = "12345678"
)

func hubSpotRoute() entries.Route {
	return entries.Route{
		Kind: entries.KindWebhook, Source: "hubspot-leads", Address: hubSpotPath, Agent: "follow-up",
		Auth: entries.Auth{Kind: entries.AuthSign, Connection: "hubspot"},
		Signing: &entries.Signing{
			Scheme: signing.SchemeHubSpot, Connection: "hubspot", Secret: hubSpotEnv, Tolerance: 300,
			DeliveryID: entries.DeliveryID{Field: "eventId"},
			Account:    &entries.Account{Field: "portalId", ID: hubSpotAccount},
		},
	}
}

func hubSpotDoor(t *testing.T) *door.Door {
	t.Helper()
	d := newDoor(t, true)
	d.Public = hubSpotPublic + "/"
	return d
}

func hubSpotDelivery(body, signedAt string, request *http.Request) door.Delivery {
	stamp := strconv.FormatInt(moment().UnixMilli(), 10)
	mac := hmac.New(sha256.New, []byte(hubSpotValue))
	mac.Write([]byte(http.MethodPost + signedAt + hubSpotPath + body + stamp))
	header := http.Header{}
	header.Set(signing.HubSpotTimestampHeader, stamp)
	header.Set(signing.HubSpotSignatureHeader, base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	return door.Delivery{
		Route: hubSpotRoute(), Header: header, Body: []byte(body), Now: moment(), Request: request,
		Env: func(key string) string {
			if key == hubSpotEnv {
				return hubSpotValue
			}
			return ""
		},
	}
}

func posted(host string) *http.Request {
	at := "http://" + host + hubSpotPath
	r := httptest.NewRequestWithContext(context.Background(), http.MethodPost, at, strings.NewReader(""))
	r.Header.Set("X-Forwarded-Host", "evil.example.com")
	r.Header.Set("X-Forwarded-Proto", "https")
	return r
}

func event(id, portal string) string {
	return `{"eventId":` + id + `,"portalId":` + portal + `,"subscriptionType":"contact.creation","objectId":501}`
}

func TestAC21TheSignedAddressIsBuiltFromThePublicAddressNeverAForgedHost(t *testing.T) {
	body := "[" + event("101", hubSpotAccount) + "]"
	got := hubSpotDoor(t).Receive(hubSpotDelivery(body, hubSpotPublic, posted("internal.local:8080")))
	if !got.Passed() || got.DeliveryID != "101" {
		t.Fatalf("a delivery signed for the public address under another Host: %+v", got)
	}
	forged := hubSpotDoor(t).Receive(hubSpotDelivery(body, "https://evil.example.com", posted("evil.example.com")))
	if forged.Status != http.StatusUnauthorized || forged.Sentence != signing.Refused {
		t.Errorf("a signature over the forged host matched: %+v", forged)
	}
	unset := newDoor(t, true).Receive(hubSpotDelivery(body, hubSpotPublic, posted("guard.example.com")))
	if unset.Status != http.StatusUnauthorized {
		t.Errorf("with no public address the Host fed the address: %+v", unset)
	}
	none := hubSpotDoor(t).Receive(hubSpotDelivery(body, hubSpotPublic, nil))
	if none.Status != http.StatusUnauthorized {
		t.Errorf("a delivery with no request line verified: %+v", none)
	}
}

func TestAC22AVerifiedArrayStartsOneRunPerIDAndARepeatedIDCountsOnce(t *testing.T) {
	body := "[" + event("101", hubSpotAccount) + "," + event("102", hubSpotAccount) + "," +
		event("101", hubSpotAccount) + "]"
	got := hubSpotDoor(t).Receive(hubSpotDelivery(body, hubSpotPublic, posted("guard.example.com")))
	if !got.Passed() || got.DeliveryID != "101,102" {
		t.Fatalf("got %+v", got)
	}
	events, _ := got.Input.(map[string]any)["events"].([]any)
	if len(events) != 2 {
		t.Errorf("the run got %d events, want each once", len(events))
	}
	for _, bad := range []string{"[]", `[{"portalId":12345678}]`, `["101"]`} {
		refused := hubSpotDoor(t).Receive(hubSpotDelivery(bad, hubSpotPublic, posted("guard.example.com")))
		if refused.Status != http.StatusBadRequest || refused.Sentence != door.NoEvents {
			t.Errorf("%s: got %+v", bad, refused)
		}
	}
}

func TestAC22AnObjectBodyIsReadAsBefore(t *testing.T) {
	got := hubSpotDoor(t).Receive(hubSpotDelivery(event("7", hubSpotAccount), hubSpotPublic, posted("a")))
	if !got.Passed() || got.DeliveryID != "7" || reflect.TypeOf(got.Input).Kind() != reflect.Map {
		t.Fatalf("got %+v", got)
	}
	if _, wrapped := got.Input.(map[string]any)["events"]; wrapped {
		t.Error("an object body was wrapped as events")
	}
	stripe := newDoor(t, false).Receive(stripeDelivery(`{"id":"evt_fake_9"}`))
	if !stripe.Passed() || stripe.DeliveryID != "evt_fake_9" {
		t.Errorf("a Stripe delivery: %+v", stripe)
	}
}

func TestAC23AnEventFromAnotherAccountStartsNothing(t *testing.T) {
	for _, body := range []string{
		"[" + event("101", hubSpotAccount) + "," + event("102", "87654321") + "]",
		event("103", "87654321"),
	} {
		got := hubSpotDoor(t).Receive(hubSpotDelivery(body, hubSpotPublic, posted("guard.example.com")))
		if got.Status != http.StatusForbidden || got.Sentence != door.OtherAccount || got.DeliveryID != "" {
			t.Errorf("%s: got %+v", body, got)
		}
	}
	held := hubSpotDelivery("["+event("104", hubSpotAccount)+"]", hubSpotPublic, posted("guard.example.com"))
	held.Route.Signing.Account = nil
	if got := hubSpotDoor(t).Receive(held); got.Status != http.StatusForbidden {
		t.Errorf("a HubSpot route holding no account let an event through: %+v", got)
	}
}
