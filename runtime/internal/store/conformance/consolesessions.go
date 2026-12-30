package conformance

import (
	"errors"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

const consoleDigest = "console-digest-1"

// keptSeal is the sealed value a record keeps so a reopen can find it unchanged.
const keptSeal = "kept"

func consoleSessions(t suite.T, h Harness) {
	t.Helper()
	t.Run("AC-2 a console pending flow is taken once and expired ones are purged", func(t suite.T) {
		consolePendingOnce(t, h)
	})
	t.Run("AC-14 a console session renews within the absolute bound and idle wins", func(t suite.T) {
		consoleRenewed(t, h)
	})
	t.Run("AC-1 a console nonce records its first use and refuses a replay", func(t suite.T) {
		consoleNonceOnce(t, h)
	})
	t.Run("AC-8 a console session survives a reopen", func(t suite.T) {
		durable(t, h)
		consoleRestarted(t, h)
	})
}

func consolePendingOnce(t suite.T, h Harness) {
	t.Helper()
	s := fresh(t, h)
	live := store.ConsolePending{Digest: consoleDigest, Nonce: "n1", Verifier: "v1", ExpiresAt: noon().Add(time.Minute)}
	old := store.ConsolePending{Digest: "d0", Nonce: "n0", ExpiresAt: noon().Add(-time.Second)}
	must(t, s.SaveConsolePending(live))
	must(t, s.SaveConsolePending(old))
	got, err := s.TakeConsolePending(consoleDigest, noon())
	if err != nil || got.Nonce != "n1" || got.Verifier != "v1" {
		t.Fatalf("the take gave %+v, %v", got, err)
	}
	if _, err := s.TakeConsolePending(consoleDigest, noon()); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a replayed take must find nothing, got %v", err)
	}
	if _, err := s.TakeConsolePending("d0", noon()); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("an expired pending flow must be purged, got %v", err)
	}
}

func consoleRenewed(t suite.T, h Harness) {
	t.Helper()
	s := fresh(t, h)
	live := store.ConsoleSession{
		Digest: consoleDigest, Issuer: "shop", Subject: "sara", Environment: "prod", Company: "acme",
		AuthTime: noon(), IdleAt: noon().Add(time.Hour), AbsoluteAt: noon().Add(8 * time.Hour),
	}
	must(t, s.SaveConsoleSession(live))
	got, err := s.RenewConsoleSession(consoleDigest, noon(), noon().Add(2*time.Hour))
	if err != nil || got.Subject != "sara" || !got.IdleAt.Equal(noon().Add(2*time.Hour)) {
		t.Fatalf("the renew gave %+v, %v", got, err)
	}
	capped, err := s.RenewConsoleSession(consoleDigest, noon().Add(time.Hour), noon().Add(20*time.Hour))
	if err != nil || !capped.IdleAt.Equal(noon().Add(8*time.Hour)) {
		t.Fatalf("the idle bound must cap at the absolute bound, got %+v, %v", capped, err)
	}
	if _, err := s.RenewConsoleSession(consoleDigest, noon().Add(9*time.Hour), noon().Add(10*time.Hour)); !errors.Is(
		err, store.ErrNotFound) {
		t.Fatalf("an over-age session must be refused, got %v", err)
	}
}

func consoleNonceOnce(t suite.T, h Harness) {
	t.Helper()
	s := fresh(t, h)
	first, err := s.RecordConsoleNonce(consoleDigest, noon(), noon().Add(time.Hour))
	if err != nil || !first {
		t.Fatalf("the first use gave %v, %v", first, err)
	}
	again, err := s.RecordConsoleNonce(consoleDigest, noon(), noon().Add(time.Hour))
	if err != nil || again {
		t.Fatalf("a replayed nonce must be refused, got %v, %v", again, err)
	}
}

func consoleRestarted(t suite.T, h Harness) {
	t.Helper()
	s := h.Fresh(t.Testing())
	must(t, s.SaveConsoleSession(store.ConsoleSession{
		Digest: consoleDigest, Issuer: "shop", Subject: keptSeal, IdleAt: noon().Add(time.Hour),
		AbsoluteAt: noon().Add(8 * time.Hour),
	}))
	again := reopen(t, h, s)
	got, err := again.RenewConsoleSession(consoleDigest, noon(), noon().Add(time.Hour))
	if err != nil || got.Subject != keptSeal {
		t.Fatalf("after a reopen the session read %+v, %v", got, err)
	}
}
