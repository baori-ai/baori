package door_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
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
	ghlEnv       = "GOHIGHLEVEL_WEBHOOK_PUBLIC_KEY"
	ghlPublished = "MCowBQYDK2VwAyEAi2HR1srL4o18O8BRa7gVJY7G7bupbN3H9AwJrHCDiOg="
	ghlLocation  = "ve9EPM428h8vShlRW1KT"
)

type ghlSigner struct {
	private ed25519.PrivateKey
	public  string
}

func newGHLSigner(t *testing.T) ghlSigner {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	return ghlSigner{private: private, public: base64.StdEncoding.EncodeToString(der)}
}

func (s ghlSigner) sign(body string) string {
	return base64.StdEncoding.EncodeToString(ed25519.Sign(s.private, []byte(body)))
}

func ghlRoute() entries.Route {
	return entries.Route{
		Kind: entries.KindWebhook, Source: "gohighlevel-leads", Address: "/webhooks/gohighlevel-leads",
		Agent: "follow-up", Auth: entries.Auth{Kind: entries.AuthSign, Connection: "gohighlevel"},
		Signing: &entries.Signing{
			Scheme: signing.SchemeEd25519, Connection: "gohighlevel", Secret: ghlEnv, Tolerance: 300,
			DeliveryID: entries.DeliveryID{Field: "webhookId"}, PublicKey: ghlPublished,
			Account: &entries.Account{Field: "locationId", ID: ghlLocation},
		},
	}
}

func ghlEvent(webhookID, location string) string {
	id := ""
	if webhookID != "" {
		id = `,"webhookId":"` + webhookID + `"`
	}
	return `{"type":"ContactCreate","locationId":"` + location + `","id":"nmFmQEsNgz6AVpgLVUJ0"` + id + `}`
}

func ghlDelivery(body, signature, key string) door.Delivery {
	header := http.Header{}
	if signature != "" {
		header.Set(signing.Ed25519SignatureHeader, signature)
	}
	return door.Delivery{
		Route: ghlRoute(), Header: header, Body: []byte(body), Now: moment(),
		Env: func(name string) string {
			if name == ghlEnv {
				return key
			}
			return ""
		},
	}
}

func TestAC20OnlyAValidHighLevelEd25519SignatureIsAcceptedAndNoClockRefusesIt(t *testing.T) {
	signer, other := newGHLSigner(t), newGHLSigner(t)
	body := ghlEvent("wh-1", ghlLocation)
	valid := ghlDelivery(body, signer.sign(body), signer.public)
	if got := newDoor(t, false).Receive(valid); !got.Passed() || got.DeliveryID != "wh-1" {
		t.Fatalf("a valid delivery: %+v", got)
	}
	later := valid
	later.Now = moment().Add(72 * time.Hour)
	if got := newDoor(t, false).Receive(later); !got.Passed() {
		t.Fatalf("HighLevel signs no timestamp, so a late delivery still verifies: %+v", got)
	}
	for name, delivery := range map[string]door.Delivery{
		"another signer":  ghlDelivery(body, other.sign(body), signer.public),
		"a changed body":  ghlDelivery(body+" ", signer.sign(body), signer.public),
		"a missing one":   ghlDelivery(body, "", signer.public),
		"the default key": ghlDelivery(body, signer.sign(body), ""),
	} {
		got := newDoor(t, false).Receive(delivery)
		if got.Passed() || got.Status != http.StatusUnauthorized || got.Sentence != signing.Refused {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestAC23AHighLevelDeliveryWithNoWebhookIDIsRefusedAndARetryStartsOneRun(t *testing.T) {
	signer := newGHLSigner(t)
	bare := ghlEvent("", ghlLocation)
	got := newDoor(t, false).Receive(ghlDelivery(bare, signer.sign(bare), signer.public))
	if got.Status != http.StatusBadRequest || got.Sentence != door.NoDeliveryID {
		t.Fatalf("a signed delivery with no webhookId: %+v", got)
	}
	body := ghlEvent("wh-2", ghlLocation)
	repeats, started := door.NewRepeats(memory.New()), 0
	start := func() (string, error) { started++; return "run-" + strconv.Itoa(started), nil }
	for range 13 {
		received := newDoor(t, false).Receive(ghlDelivery(body, signer.sign(body), signer.public))
		call := door.Repeatable{Key: received.DeliveryID, Body: []byte(body), Now: moment()}
		if _, err := repeats.Once(door.DeliveryRepeat(ghlRoute(), call), start); err != nil {
			t.Fatal(err)
		}
	}
	if started != 1 {
		t.Fatalf("an original and its twelve retries started %d runs", started)
	}
}

func TestAC23AHighLevelEventFromAnotherLocationOrARouteWithNoAccountStartsNothing(t *testing.T) {
	signer := newGHLSigner(t)
	other := ghlEvent("wh-3", "another-location")
	got := newDoor(t, false).Receive(ghlDelivery(other, signer.sign(other), signer.public))
	if got.Status != http.StatusForbidden || got.Sentence != door.OtherAccount {
		t.Fatalf("an event from another location: %+v", got)
	}
	body := ghlEvent("wh-4", ghlLocation)
	held := ghlDelivery(body, signer.sign(body), signer.public)
	held.Route.Signing.Account = nil
	if got := newDoor(t, false).Receive(held); got.Status != http.StatusForbidden {
		t.Fatalf("an ed25519 route holding no account let an event through: %+v", got)
	}
}

func TestAC20ThePublishedKeyStandsInOnlyForEd25519AndNeverAsAnHMACSecret(t *testing.T) {
	body := ghlEvent("wh-5", ghlLocation)
	unset := ghlDelivery(body, "", "")
	unset.Route.Signing.Scheme = signing.SchemeHMAC
	if got := newDoor(t, false).Receive(unset); got.Status != http.StatusServiceUnavailable {
		t.Fatalf("an hmac route must not read a public key as its secret: %+v", got)
	}
	bare := ghlDelivery(body, "", "")
	bare.Route.Signing.PublicKey = ""
	if got := newDoor(t, false).Receive(bare); got.Status != http.StatusServiceUnavailable ||
		got.Sentence != door.Unset(ghlEnv) {
		t.Fatalf("an ed25519 route with no key at all: %+v", got)
	}
}
