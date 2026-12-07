package inputs_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/brain/braintest"
	"github.com/baori-ai/baori/runtime/internal/brain/inputs"
	"github.com/baori-ai/baori/runtime/internal/brain/picture"
	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/signing"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
)

const (
	stripeValue = "fake-stripe-signing-value"
	stripeEnv   = "STRIPE_WEBHOOK_SECRET"
	tenant      = "default"
	toolStripe  = "stripe"
	connection  = "payments"
)

func noon() time.Time {
	return time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
}

func route() entries.Route {
	return entries.Route{
		Kind: entries.KindWebhook, Source: toolStripe, Address: "/webhooks/stripe", Agent: "intake",
		Auth: entries.Auth{Kind: entries.AuthSign, Connection: connection},
		Signing: &entries.Signing{
			Scheme: signing.SchemeStripe, Connection: connection, Secret: stripeEnv, Tolerance: 300,
			DeliveryID: entries.DeliveryID{Field: "id"},
		},
	}
}

type rig struct {
	handler http.Handler
	picture brain.Picture
	desk    *frontdesk.Inside
	sealed  picture.Sealed
}

func settings() brain.Settings {
	s := braintest.Settings()
	s.Inputs = []brain.Input{{Connection: connection, Events: []string{"signed-up"}, Tool: toolStripe}}
	return s
}

func newRig(t *testing.T, queue func(brain.Picture) brain.Picture) *rig {
	t.Helper()
	sealer, err := memory.NewSealer(bytes.Repeat([]byte{7}, 32), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	fake := braintest.NewPicture(settings())
	sealed := picture.Sealed{
		Picture: fake, Keys: picture.NewKeyring(sealer, &picture.MemoryVault{}, rand.Reader), Settings: settings(),
	}
	var held brain.Picture = sealed
	if queue != nil {
		held = queue(sealed)
	}
	desk := frontdesk.NewInside(noon)
	handler := inputs.Handler(inputs.Deps{
		Receiver: &door.Door{Limiter: door.NewLimiter()},
		Route: func(name string) (entries.Route, bool) {
			return route(), name == connection
		},
		Settings: settings(), Picture: held, Desk: desk, Tenant: tenant, Now: noon,
		Env: func(key string) string {
			if key == stripeEnv {
				return stripeValue
			}
			return ""
		},
	})
	return &rig{handler: handler, picture: fake, desk: desk, sealed: sealed}
}

func (r *rig) post(name, body, signedWith string) *httptest.ResponseRecorder {
	stamp := strconv.FormatInt(noon().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(signedWith))
	mac.Write([]byte(stamp + "." + body))
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/brain/inputs/"+name,
		strings.NewReader(body))
	request.SetPathValue("connection", name)
	request.Header.Set("Stripe-Signature", "t="+stamp+",v1="+hex.EncodeToString(mac.Sum(nil)))
	recorder := httptest.NewRecorder()
	r.handler.ServeHTTP(recorder, request)
	return recorder
}

const delivery = `{"id":"dlv_1","events":[` +
	`{"sourceId":"evt_1","what":"signed-up","touches":[{"kind":"signup","keys":[` +
	`{"tool":"stripe","name":"email","value":"ada@example.com","personal":false}]}]},` +
	`{"sourceId":"evt_2","what":"refunded","touches":[]},` +
	`{"what":"signed-up","touches":[]}]}`

func (r *rig) queued(t *testing.T) int64 {
	t.Helper()
	count, err := picture.Queued(context.Background(), r.desk, tenant)
	if err != nil {
		t.Fatal(err)
	}
	return count
}

// @obligation AC-98
// TestInputsQueueWithoutARun posts a signed delivery and a forged one: the first is queued and counted on the front
// desk, with no run started, its personal key digested and what it does not file ignored; the second is refused.
func TestInputsQueueWithoutARun(t *testing.T) {
	r := newRig(t, nil)
	forged := r.post(connection, delivery, "another-value")
	if forged.Code != http.StatusUnauthorized || r.queued(t) != 0 {
		t.Fatalf("a forged delivery gave %d and counted %d", forged.Code, r.queued(t))
	}
	good := r.post(connection, delivery, stripeValue)
	var answer map[string]int
	if err := json.Unmarshal(good.Body.Bytes(), &answer); err != nil {
		t.Fatal(err)
	}
	if good.Code != http.StatusAccepted || answer["queued"] != 1 || answer["ignored"] != 2 || r.queued(t) != 1 {
		t.Fatalf("a signed delivery gave %d %v and counted %d", good.Code, answer, r.queued(t))
	}
	r.holdsOnlyTheDigest(t)
	again := r.post(connection, delivery, stripeValue)
	if !strings.Contains(again.Body.String(), `"duplicate":1`) || r.queued(t) != 1 {
		t.Fatalf("a repeat delivery gave %s and counted %d", again.Body.String(), r.queued(t))
	}
}

// holdsOnlyTheDigest checks the queued key no longer holds the email's own text. The digest is hex, so it can hold
// "ada" by chance; an at sign or "example" it never can.
func (r *rig) holdsOnlyTheDigest(t *testing.T) {
	t.Helper()
	page, _, err := r.picture.Take(context.Background(), tenant, "", 10)
	if err != nil || len(page) != 1 || page[0].Tool != toolStripe {
		t.Fatalf("the queue holds %+v %v", page, err)
	}
	if value := page[0].Touches[0].Keys[0].Value; strings.Contains(value, "@") || strings.Contains(value, "example") {
		t.Fatalf("the queue holds the email: %+v", page[0])
	}
}

type brokenQueue struct{ brain.Picture }

func (brokenQueue) Queue(context.Context, string, []brain.Happening) (int, error) {
	return 0, errors.New("down")
}

// @obligation AC-98
// TestInputsRefuseWhatTheBrainDoesNotFile covers a connection that is no input, a body over the cap, a queue that
// fails and a single event posted without a list.
func TestInputsRefuseWhatTheBrainDoesNotFile(t *testing.T) {
	r := newRig(t, nil)
	if got := r.post("hubspot", delivery, stripeValue); got.Code != http.StatusNotFound {
		t.Errorf("an unknown connection gave %d", got.Code)
	}
	big := `{"id":"dlv_2","pad":"` + strings.Repeat("x", inputs.MaxBody) + `"}`
	if got := r.post(connection, big, stripeValue); got.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("a body over the cap gave %d", got.Code)
	}
	one := `{"id":"evt_9","what":"signed-up","touches":[{"kind":"signup","keys":[]}]}`
	if got := r.post(connection, one, stripeValue); got.Code != http.StatusAccepted || r.queued(t) != 1 {
		t.Errorf("a single event gave %d and counted %d", got.Code, r.queued(t))
	}
	broken := newRig(t, func(p brain.Picture) brain.Picture { return brokenQueue{p} })
	if got := broken.post(connection, delivery, stripeValue); got.Code != http.StatusServiceUnavailable {
		t.Errorf("a queue that failed gave %d", got.Code)
	}
}
