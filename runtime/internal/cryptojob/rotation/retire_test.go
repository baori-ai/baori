package rotation_test

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/rotation"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

func retirement(w *world, d wire.Driver, log *slog.Logger) rotation.Retirement {
	return rotation.Retirement{
		Store: w.store, Driver: d, Targets: targets(), Now: func() time.Time { return start().Add(4 * day) }, Log: log,
	}
}

func TestAC47RetiringIsRefusedWhileAnyValueUsesTheOldKey(t *testing.T) {
	const m = 13
	back := fake.New()
	w := newWorld(t, back, m)
	ctx := context.Background()
	refused(t, retirement(w, back, nil).Retire(ctx, w.memoryID), "13 sealed values use key "+string(w.memoryID))
	if _, err := sweepAt(w, &killed{Driver: back, after: 5}, nil).Run(ctx); !errors.Is(err, errKilled) {
		t.Fatal(err)
	}
	refused(t, retirement(w, back, nil).Retire(ctx, w.memoryID), "8 sealed values use key "+string(w.memoryID))
	refused(t, retirement(w, back, nil).Retire(ctx, newID), "is the current memory key")
	if k, _ := w.store.Get(ctx, w.memoryID); k.ValidTo != nil {
		t.Fatal("a refused retirement wrote a valid-to")
	}
	if _, err := sweepAt(w, back, nil).Run(ctx); err != nil {
		t.Fatal(err)
	}
	counts, err := rotation.FinalPass(ctx, back, targets(), start().Add(4*day))
	if err != nil || counts[w.memoryID] != 0 || counts[newID] != m {
		t.Fatalf("the final pass counted %v (%v)", counts, err)
	}
	if err := retirement(w, back, nil).Retire(ctx, w.memoryID); err != nil {
		t.Fatalf("after a final pass counting zero: %v", err)
	}
	retiredOnDay4(t, w, back)
}

// refused checks a retirement was refused with ErrInUse in a sentence holding want.
func refused(t *testing.T, err error, want string) {
	t.Helper()
	if !errors.Is(err, rotation.ErrInUse) || !strings.Contains(strings.ReplaceAll(err.Error(), "still ", ""), want) {
		t.Fatalf("got %v, want a refusal saying %q", err, want)
	}
}

// retiredOnDay4 checks the old key carries valid-to day 4 and the progress names only the new key.
func retiredOnDay4(t *testing.T, w *world, d wire.Driver) {
	t.Helper()
	k, _ := w.store.Get(context.Background(), w.memoryID)
	if k.ValidTo == nil || !k.ValidTo.Equal(start().Add(4*day)) {
		t.Fatalf("the retired key has valid-to %v", k.ValidTo)
	}
	progress, _ := rotation.LoadProgress(context.Background(), d)
	if len(progress.KeyIDs) != 1 || progress.KeyIDs[0] != newID {
		t.Fatalf("the progress record names key ids %v, want only %s", progress.KeyIDs, newID)
	}
}

func TestAC47RetirementRefusesAnUnknownOrOtherKeyAndStopsOnAFailure(t *testing.T) {
	ctx := context.Background()
	back := fake.New()
	w := newWorld(t, back, 1)
	if _, err := sweepAt(w, back, nil).Run(ctx); err != nil {
		t.Fatal(err)
	}
	if err := retirement(w, back, nil).Retire(ctx, "s1:unknown"); err == nil {
		t.Fatal("an unknown key was retired")
	}
	server, _ := w.store.List(ctx, keystore.PurposeServerSigning)
	if err := retirement(w, back, nil).Retire(ctx, server[0].ID); !errors.Is(err, rotation.ErrInUse) {
		t.Fatalf("a server key was retired as a memory key: %v", err)
	}
	for _, fail := range []string{"Current", "MarkRetired"} {
		r := retirement(w, back, nil)
		r.Store = brokenStore{Store: w.store, fail: fail}
		if err := r.Retire(ctx, w.memoryID); !errors.Is(err, errDown) {
			t.Fatalf("%s failing: %v", fail, err)
		}
	}
	r := retirement(w, &brokenDriver{Driver: back, fail: "ScanRelock", from: 1}, nil)
	if err := r.Retire(ctx, w.memoryID); !errors.Is(err, errDown) {
		t.Fatalf("a final pass that cannot page: %v", err)
	}
	r = retirement(w, &brokenDriver{Driver: back, fail: "Get", from: 1}, nil)
	if err := r.Retire(ctx, w.memoryID); !errors.Is(err, errDown) {
		t.Fatalf("a final pass that cannot read its progress: %v", err)
	}
}

func TestAC47AnEnvironmentKeyIsNotRetiredWhileAValueWithNoHeaderIsLeft(t *testing.T) {
	ctx := context.Background()
	legacy := fake.New()
	lw := newWorld(t, legacy, 0)
	key := wire.Key{Tenant: tenant, Memory: notes, SubjectKind: kind, SubjectDigest: "d-legacy"}
	body := wire.Body{
		Fields:   map[string]any{field: base64.StdEncoding.EncodeToString(make([]byte, 40))},
		Envelope: wire.Envelope{Sealed: []string{field}},
	}
	if _, err := legacy.PutIfVersion(ctx, wire.Put{Key: key, Body: body}); err != nil {
		t.Fatal(err)
	}
	envKey := cryptojob.KeyID(keystore.EnvPrefix + "live")
	from := start()
	if err := lw.store.Add(ctx, keystore.Entry{
		ID: envKey, Algorithm: loaded(t).Sealing.Cipher, Purpose: keystore.PurposeMemorySeal, Generation: "env",
		ValidFrom: from, AnnounceAt: &from,
	}, randomBytes(t, 32)); err != nil {
		t.Fatal(err)
	}
	if err := retirement(lw, legacy, nil).Retire(ctx, envKey); !errors.Is(err, rotation.ErrInUse) {
		t.Fatalf("an environment key was retired while a value with no header is left: %v", err)
	}
}
