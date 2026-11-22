package picture_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/brain/picture"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
)

func personal(value string) brain.Key {
	return brain.Key{Tool: stripe, Name: keyMail, Value: value, Personal: true}
}

// @obligation AC-96
// TestTheWireRoundTripsAHappening puts a happening on the wire and back, a holder and a touch with none.
func TestTheWireRoundTripsAHappening(t *testing.T) {
	h := signup(stripe, "evt_1", noon(), personal("d"))
	h.Touches[0].Holder = &brain.Holder{Kind: brain.HolderPerson, Name: finance}
	h.Touches = append(h.Touches, brain.Touch{Kind: "invoice"})
	raw, err := json.Marshal(picture.HappeningWire(h))
	if err != nil {
		t.Fatal(err)
	}
	var back picture.WireHappening
	if err = json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	got := back.Happening()
	if got.SourceID != h.SourceID || got.Touches[0].Holder.Name != finance || got.Touches[1].Holder != nil {
		t.Fatalf("the happening came back as %+v", got)
	}
	if !got.Touches[0].Keys[0].Personal || !got.At.Equal(h.At) || got.FromKind != brain.FromTool {
		t.Fatalf("the happening lost its key flag, time or source: %+v", got)
	}
}

// @obligation AC-96
// TestAThingWithNoLinksIsShownWithAnEmptyList puts a thing on the wire as picture.json requires.
func TestAThingWithNoLinksIsShownWithAnEmptyList(t *testing.T) {
	thing, _ := json.Marshal(picture.ThingWire(brain.Thing{ID: "t", Group: brain.GroupMoney, Kind: "invoice"}))
	if !strings.Contains(string(thing), `"links":[]`) || !strings.Contains(string(thing), `"group":"money"`) {
		t.Fatalf("the thing is %s", thing)
	}
}

type brokenVault struct {
	sealed     string
	read, keep error
	found      bool
}

func (v brokenVault) Sealed(context.Context, string) (string, bool, error) {
	return v.sealed, v.found, v.read
}

func (v brokenVault) Keep(context.Context, string, string) error {
	return v.keep
}

func ring(t *testing.T, vault picture.Vault, random io.Reader) *picture.Keyring {
	t.Helper()
	sealer, err := memory.NewSealer(memoryKey(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return picture.NewKeyring(sealer, vault, random)
}

// @obligation AC-96
// TestAKeyringFailsClosedOnEveryVaultAndSealFault reads each way the tenant key cannot be had: a vault that cannot be
// read or written, a key that does not open, a key that is not a key, and no randomness.
func TestAKeyringFailsClosedOnEveryVaultAndSealFault(t *testing.T) {
	boom := errors.New("down")
	sealer, _ := memory.NewSealer(memoryKey(), rand.Reader)
	number, _ := sealer.SealValue(7, []byte("baori brain picture tenant key v1\x00"+tenant))
	cases := map[string]*picture.Keyring{
		"the vault cannot be read":     ring(t, brokenVault{read: boom}, rand.Reader),
		"the vault cannot be written":  ring(t, brokenVault{keep: boom}, rand.Reader),
		"the sealed key does not open": ring(t, brokenVault{found: true, sealed: "bm90IHNlYWxlZA=="}, rand.Reader),
		"the sealed key is no key":     ring(t, brokenVault{found: true, sealed: number}, rand.Reader),
		"there is no randomness":       ring(t, &picture.MemoryVault{}, iotest.ErrReader(boom)),
	}
	for name, keys := range cases {
		if _, err := keys.Digest(context.Background(), tenant, keyMail, adaEmail); err == nil {
			t.Errorf("%s, and a digest was made", name)
		}
	}
}

// @obligation AC-96
// TestASealedPictureRefusesWhatItCannotDigest queues, files and parks through a keyring that fails.
func TestASealedPictureRefusesWhatItCannotDigest(t *testing.T) {
	ctx := context.Background()
	keys := ring(t, brokenVault{read: errors.New("down")}, rand.Reader)
	sealed := picture.Sealed{Picture: nil, Keys: keys, Settings: newSettings()}
	h := signup(stripe, "evt_1", noon(), brain.Key{Tool: stripe, Name: keyMail, Value: adaEmail})
	if _, err := sealed.Queue(ctx, tenant, []brain.Happening{h}); err == nil {
		t.Error("a queue went through a keyring that failed")
	}
	if _, err := sealed.File(ctx, tenant, h); err == nil {
		t.Error("a filing went through a keyring that failed")
	}
	if err := sealed.Park(ctx, tenant, h, errors.New("down")); err == nil {
		t.Error("a parking went through a keyring that failed")
	}
}

// @obligation AC-96
// TestADigestedKeyIsNotDigestedTwice files a key that is a digest already and finds it kept as it came.
func TestADigestedKeyIsNotDigestedTwice(t *testing.T) {
	ctx, w := context.Background(), newWorld(t)
	digest, _ := w.keys.Digest(ctx, tenant, keyMail, adaEmail)
	again := filed(t, w, signup(stripe, "evt_1", noon(), personal(digest)))
	stored := rows(t, w, `SELECT value FROM brain_keys`)
	if len(again.Things) != 1 || len(stored) != 1 || stored[0] != digest {
		t.Fatalf("a digest was digested again: %v", stored)
	}
}

type failingDesk struct{ frontdesk.Desk }

func (failingDesk) Get(context.Context, frontdesk.Key) (frontdesk.Item, bool, error) {
	return frontdesk.Item{}, false, frontdesk.ErrUnreachable
}

func (failingDesk) Increment(context.Context, frontdesk.Key, int64, time.Time) (int64, error) {
	return 0, frontdesk.ErrUnreachable
}

type countlessDesk struct{ frontdesk.Desk }

func (countlessDesk) Increment(context.Context, frontdesk.Key, int64, time.Time) (int64, error) {
	return 0, frontdesk.ErrUnreachable
}

// @obligation AC-100
// TestTheCounterEdgesHold covers a count of zero, a counter that ran below zero, a desk that fails, and a count that
// cannot move after a page is filed.
func TestTheCounterEdgesHold(t *testing.T) {
	ctx, w := context.Background(), newWorld(t)
	if err := picture.Count(ctx, w.desk, tenant, 0, noon()); err != nil {
		t.Fatal(err)
	}
	must(t, picture.Count(ctx, w.desk, tenant, -5, noon()))
	if left, err := picture.Queued(ctx, w.desk, tenant); err != nil || left != 0 {
		t.Fatalf("a counter below zero read %d %v", left, err)
	}
	if _, err := picture.Queued(ctx, failingDesk{}, tenant); err == nil {
		t.Error("a desk that failed was read")
	}
	if err := picture.Count(ctx, failingDesk{}, tenant, 1, noon()); err == nil {
		t.Error("a desk that failed was counted on")
	}
	must(t, picture.Count(ctx, w.desk, tenant, 10, noon()))
	queueMany(t, w, 1)
	intake := w.intake()
	intake.Desk = countlessDesk{Desk: w.desk}
	if _, err := intake.Tick(ctx, tenant); err == nil {
		t.Error("a count that could not move was not reported")
	}
}
