package door_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
)

const (
	airtableEnv    = "AIRTABLE_WEBHOOK_MAC_SECRET"
	airtableHeader = "X-Airtable-Content-MAC"
	airtablePath   = "/webhooks/airtable-changes"
	airtableBase   = "appFixture0000001"
	airtablePing   = "webhook.ping"
	airtableShape  = `{"type":"object","required":["base","webhook","timestamp"],` +
		`"properties":{"base":{"type":"object"},"webhook":{"type":"object"},"timestamp":{"type":"string"}}}`
	airtableRoute = `{"entries":1,"routes":[{"kind":"webhook","source":"airtable-changes","address":"` +
		airtablePath + `","agent":"tracker","file":"entries/agents.ts",` +
		`"auth":{"kind":"signature","connection":"airtable"},"public":false,"signing":{"scheme":"hmac-sha256",` +
		`"connection":"airtable","secret":"` + airtableEnv + `","tolerance":300,"deliveryId":{"field":"timestamp"},` +
		`"account":{"field":"base.id","id":"` + airtableBase + `"},"signatureHeader":"` + airtableHeader + `",` +
		`"encoding":"hex","prefix":"hmac-sha256=","timestamp":false,"secretEncoding":"base64"},` +
		`"events":{"type":{"field":"webhook","present":"` + airtablePing + `"},"id":{"field":"timestamp"},` +
		`"occurredAt":{"field":"timestamp","unit":"iso"},"on":{"` + airtablePing + `":` + airtableShape + `}}}]}`
	airtableMacText = "fixture-airtable-mac-\x01\xfe-planted-17"
	airtableSent    = `{"base":{"id":"` + airtableBase + `"},"webhook":{"id":"achFixture0000001"},` +
		`"timestamp":"2026-11-07T05:59:00.000Z"}`
)

func airtableSigned(t *testing.T, body string) door.Delivery {
	t.Helper()
	return airtableDelivery(t, body, airtableMAC([]byte(airtableMacText), body))
}

func airtableMAC(key []byte, body string) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(body))
	return "hmac-sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func airtableDelivery(t *testing.T, body, mac string) door.Delivery {
	t.Helper()
	table, err := entries.Parse([]byte(airtableRoute))
	if err != nil {
		t.Fatal(err)
	}
	header := http.Header{}
	header.Set("Content-Type", "application/json")
	if mac != "" {
		header.Set(airtableHeader, mac)
	}
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost,
		"http://guard.example.com"+airtablePath, strings.NewReader(body))
	secret := base64.StdEncoding.EncodeToString([]byte(airtableMacText))
	return door.Delivery{
		Route: table.Routes[0], Header: header, Body: []byte(body), Now: moment(), Request: request,
		Env: func(key string) string { return map[string]string{airtableEnv: secret}[key] },
	}
}

func TestAC20AnAirtablePingMACedWithTheDecodedSecretPassesAndAWrongOrMissingOneIsRefused(t *testing.T) {
	got := newDoor(t, true).Receive(airtableDelivery(t, airtableSent, airtableMAC([]byte(airtableMacText), airtableSent)))
	if !got.Passed() || got.DeliveryID != "2026-11-07T05:59:00.000Z" {
		t.Fatalf("a signed Airtable ping: %+v", got)
	}
	encoded := []byte(base64.StdEncoding.EncodeToString([]byte(airtableMacText)))
	for name, mac := range map[string]string{
		"a wrong key":         airtableMAC([]byte("fixture-other"), airtableSent),
		"the base64 as a key": airtableMAC(encoded, airtableSent),
		"no MAC":              "",
		"another body":        airtableMAC([]byte(airtableMacText), strings.Replace(airtableSent, "05:59", "06:00", 1)),
		"no prefix":           strings.TrimPrefix(airtableMAC([]byte(airtableMacText), airtableSent), "hmac-sha256="),
	} {
		got := newDoor(t, true).Receive(airtableDelivery(t, airtableSent, mac))
		if got.Status != http.StatusUnauthorized || strings.Contains(got.Sentence, string(encoded)) {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestAC23AnAirtablePingIsOneEventKeyedByItsTimeAndAPingForAnotherBaseOrWithNoTimeStartsNothing(t *testing.T) {
	table, _ := entries.Parse([]byte(airtableRoute))
	plan := func(body string) door.Plan {
		return newDoor(t, true).ReceiveEvents(airtableSigned(t, body), table.Routes)
	}
	first, again := plan(airtableSent), plan(airtableSent)
	if !first.Passed() || len(first.Runs) != 1 || first.Runs[0].Type != airtablePing {
		t.Fatalf("a ping planned %+v", first)
	}
	if first.Runs[0].Repeat.Key != again.Runs[0].Repeat.Key {
		t.Fatal("a repeated ping must share its key")
	}
	other := strings.Replace(airtableSent, airtableBase, "appOther000000001", 1)
	if got := newDoor(t, true).Receive(airtableSigned(t, other)); got.Status !=
		http.StatusForbidden {
		t.Fatalf("a ping for another base: %+v", got)
	}
	bare := strings.Replace(airtableSent, `,"timestamp":"2026-11-07T05:59:00.000Z"`, "", 1)
	if got := newDoor(t, true).Receive(airtableSigned(t, bare)); got.Status !=
		http.StatusBadRequest {
		t.Fatalf("a ping with no timestamp: %+v", got)
	}
}
