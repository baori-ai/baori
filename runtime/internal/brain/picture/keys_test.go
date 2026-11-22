package picture_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/brain/picture"
	"github.com/baori-ai/baori/runtime/internal/memory"
)

const adaEmail = "ada.lovelace@example.com"

// @obligation AC-96
// TestPersonalKeysAreKeyedDigests queues and files a signup with an email and finds the store, the logs and every
// answer holding only the keyed digest, under a tenant key sealed with the memory key and kept apart.
func TestPersonalKeysAreKeyedDigests(t *testing.T) {
	ctx, w := context.Background(), newWorld(t)
	h := signup(stripe, "evt_1", noon(), key(stripe, keyMail, adaEmail), key(stripe, "customer", "cus_1"))
	queued, err := w.picture.Queue(ctx, tenant, []brain.Happening{h})
	must(t, err)
	must(t, countQueued(w, int64(queued)))
	waiting := rows(t, w, `SELECT body FROM brain_waiting`)
	if len(waiting) != 1 || strings.Contains(waiting[0], adaEmail) {
		t.Fatalf("the queue holds the email: %v", waiting)
	}
	if _, err = w.intake().Tick(ctx, tenant); err != nil {
		t.Fatal(err)
	}
	digest, err := w.keys.Digest(ctx, tenant, keyMail, adaEmail)
	must(t, err)
	stored := rows(t, w, `SELECT value FROM brain_keys WHERE name = 'email'`)
	if len(stored) != 1 || stored[0] != digest || !strings.HasPrefix(digest, "hmac-sha256:") {
		t.Fatalf("the store holds %v, want the digest %s", stored, digest)
	}
	things, _, _ := w.picture.Things(ctx, tenant, brain.Query{})
	shown, _ := json.Marshal(picture.ThingWire(things[0]))
	m, _ := w.picture.Measures(ctx, tenant, noon())
	texts := map[string]string{"thing": string(shown), "measures": fmt.Sprintf("%+v", m), "log": w.logs.String()}
	for name, text := range texts {
		if strings.Contains(text, adaEmail) {
			t.Errorf("the %s carries the email: %s", name, text)
		}
	}
	if things[0].DataClass != brain.ClassPersonal {
		t.Errorf("the thing with a personal key is %s", things[0].DataClass)
	}
}

// @obligation AC-96
// TestTheTenantKeyIsSealedApartAndStable keeps the key sealed in the vault, opens it only with the memory key, gives
// one tenant one digest across keyrings and another tenant another.
func TestTheTenantKeyIsSealedApartAndStable(t *testing.T) {
	ctx, w := context.Background(), newWorld(t)
	digest, err := w.keys.Digest(ctx, tenant, keyMail, adaEmail)
	must(t, err)
	sealed, found, _ := w.vault.Sealed(ctx, tenant)
	if !found || strings.Contains(sealed, digest) || strings.Contains(sealed, adaEmail) {
		t.Fatalf("the vault holds %q", sealed)
	}
	sealer, _ := memory.NewSealer(memoryKey(), rand.Reader)
	again, err := picture.NewKeyring(sealer, w.vault, rand.Reader).Digest(ctx, tenant, keyMail, adaEmail)
	other, _ := w.keys.Digest(ctx, "globex", keyMail, adaEmail)
	if err != nil || again != digest || other == digest {
		t.Fatalf("a second keyring gave %q and %v; another tenant gave %q; want %q", again, err, other, digest)
	}
	wrong, _ := memory.NewSealer(bytes.Repeat([]byte{9}, 32), rand.Reader)
	if _, err = picture.NewKeyring(wrong, w.vault, rand.Reader).Digest(ctx, tenant, keyMail, adaEmail); err == nil {
		t.Error("a tenant key opened under another memory key")
	}
}
