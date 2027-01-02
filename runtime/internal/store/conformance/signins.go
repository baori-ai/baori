package conformance

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// SignInHarness makes the sign-ins under test. Reopen closes them and opens the same again, nil for a store that keeps
// nothing; Second opens another handle beside them, as a second guard would, nil to use the same.
type SignInHarness struct {
	Fresh  func(t *testing.T) store.SignIns
	Reopen func(t *testing.T, s store.SignIns) store.SignIns
	Second func(t *testing.T, s store.SignIns) store.SignIns
}

const (
	signInConn = "calendar"
	annActor   = "ann"
	bobActor   = "bob"
)

func signInOf(tenant, actor, sealed string) store.SignIn {
	return store.SignIn{
		Connection: signInConn, Tenant: tenant, Actor: actor, Sealed: sealed,
		Scopes: []string{"read"}, ExpiresAt: noon().Add(time.Hour), At: noon(),
	}
}

// SignIns runs every token custody check (AC-62).
func SignIns(t *testing.T, h SignInHarness) {
	t.Helper()
	t.Run("AC-61 a pending sign-in is taken once and expired ones are purged", func(t *testing.T) { pendingOnce(t, h) })
	t.Run("AC-59 one row per tenant connection and actor", func(t *testing.T) { oneRow(t, h) })
	t.Run("AC-60 needs sign-in is set in one write", func(t *testing.T) { needsSignIn(t, h) })
	t.Run("AC-66 a withdrawal leaves no copy", func(t *testing.T) { withdrawn(t, h) })
	t.Run("AC-66 a renewal never brings back a withdrawn row", func(t *testing.T) { renewed(t, h) })
	t.Run("AC-66 a renewal or refusal of a replaced row leaves the new sign-in", func(t *testing.T) { replaced(t, h) })
	t.Run("AC-43 a tenant erase withdraws every sign-in", func(t *testing.T) { cascade(t, h) })
	t.Run("AC-68 the list is paged and the counts are one tenant's names and numbers", func(t *testing.T) { paged(t, h) })
	t.Run("AC-63 the counts leave out rows marked needs-sign-in and keep their connection", func(t *testing.T) {
		countedByState(t, h)
	})
	t.Run("AC-29 AC-30 the refresh lock is one holder at a time with a lease", func(t *testing.T) { locked(t, h) })
	if h.Reopen != nil {
		t.Run("a restart keeps the sign-ins", func(t *testing.T) { restarted(t, h) })
	}
}

func check(t *testing.T, ok bool, format string, args ...any) {
	t.Helper()
	if !ok {
		t.Fatalf(format, args...)
	}
}

func pendingOnce(t *testing.T, h SignInHarness) {
	t.Helper()
	s := h.Fresh(t)
	live := store.Pending{
		Kind: store.PendingState, Digest: "d1", Connection: signInConn, Tenant: tenantA,
		Actor: annActor, Verifier: "sealed-verifier", ExpiresAt: noon().Add(time.Minute),
	}
	old := live
	old.Digest, old.ExpiresAt = "d0", noon().Add(-time.Second)
	check(t, s.SavePending(live) == nil && s.SavePending(old) == nil, "saving pending sign-ins failed")
	got, err := s.TakePending(store.PendingState, "d1", noon())
	check(t, err == nil && got.Actor == annActor && got.Verifier == "sealed-verifier", "the take gave %+v, %v", got, err)
	_, err = s.TakePending(store.PendingState, "d1", noon())
	check(t, errors.Is(err, store.ErrNotFound), "a replayed take must find nothing, got %v", err)
	_, err = s.TakePending(store.PendingState, "d0", noon().Add(-time.Hour))
	check(t, errors.Is(err, store.ErrNotFound), "an expired pending sign-in must be purged, got %v", err)
	_, err = s.TakePending(store.PendingLink, "d1", noon())
	check(t, errors.Is(err, store.ErrNotFound), "a state is not a link, got %v", err)
}

func oneRow(t *testing.T, h SignInHarness) {
	t.Helper()
	s := h.Fresh(t)
	check(t, s.SaveSignIn(signInOf(tenantA, store.InstallationActor, "first")) == nil, "saving failed")
	check(t, s.SaveSignIn(signInOf(tenantA, store.InstallationActor, "second")) == nil, "saving again failed")
	rows, err := s.ListSignIns(signInConn, tenantA, "", 10)
	check(t, err == nil && len(rows) == 1 && rows[0].Sealed == "second", "want one row, got %+v, %v", rows, err)
	_, err = s.ReadSignIn(signInConn, "tenant-b", store.InstallationActor)
	check(t, errors.Is(err, store.ErrNotFound), "another tenant must find nothing, got %v", err)
}

func needsSignIn(t *testing.T, h SignInHarness) {
	t.Helper()
	s := h.Fresh(t)
	check(t, s.SaveSignIn(signInOf(tenantA, annActor, "x")) == nil, "saving failed")
	check(t, s.MarkNeedsSignIn(signInConn, tenantA, annActor, "x") == nil, "marking failed")
	got, err := s.ReadSignIn(signInConn, tenantA, annActor)
	check(t, err == nil && got.NeedsSignIn && got.ExpiresAt.Equal(noon().Add(time.Hour)), "got %+v, %v", got, err)
	check(t, slices.Equal(got.Scopes, []string{"read"}), "the granted scopes must be kept, got %v", got.Scopes)
	err = s.MarkNeedsSignIn(signInConn, tenantA, bobActor, "x")
	check(t, errors.Is(err, store.ErrNotFound), "marking a missing row must say so, got %v", err)
}

func withdrawn(t *testing.T, h SignInHarness) {
	t.Helper()
	s := h.Fresh(t)
	check(t, s.SaveSignIn(signInOf(tenantA, annActor, "x")) == nil, "saving failed")
	gone, err := s.DeleteSignIn(signInConn, tenantA, annActor)
	check(t, gone && err == nil, "the delete gave %v, %v", gone, err)
	_, err = s.ReadSignIn(signInConn, tenantA, annActor)
	check(t, errors.Is(err, store.ErrNotFound), "a withdrawn row must be gone, got %v", err)
	again, err := s.DeleteSignIn(signInConn, tenantA, annActor)
	check(t, !again && err == nil, "a second delete gave %v, %v", again, err)
}

func renewed(t *testing.T, h SignInHarness) {
	t.Helper()
	s := h.Fresh(t)
	check(t, s.SaveSignIn(signInOf(tenantA, annActor, "old")) == nil, "saving failed")
	later := signInOf(tenantA, annActor, "new")
	later.ExpiresAt = noon().Add(2 * time.Hour)
	check(t, s.RenewSignIn(later, "old") == nil, "renewing a row that is there failed")
	got, err := s.ReadSignIn(signInConn, tenantA, annActor)
	check(t, err == nil && got.Sealed == "new" && got.ExpiresAt.Equal(later.ExpiresAt), "got %+v, %v", got, err)
	_, _ = s.DeleteSignIn(signInConn, tenantA, annActor)
	err = s.RenewSignIn(later, "new")
	check(t, errors.Is(err, store.ErrNotFound), "renewing a withdrawn row must say it is gone, got %v", err)
	_, err = s.ReadSignIn(signInConn, tenantA, annActor)
	check(t, errors.Is(err, store.ErrNotFound), "a renewal brought back a withdrawn row: %v", err)
}

// replaced withdraws and signs in again between the read a refresh started from and its write, as a person who
// withdraws and signs in again during a slow vendor call does.
func replaced(t *testing.T, h SignInHarness) {
	t.Helper()
	s := h.Fresh(t)
	check(t, s.SaveSignIn(signInOf(tenantA, annActor, "read")) == nil, "saving failed")
	read, err := s.ReadSignIn(signInConn, tenantA, annActor)
	check(t, err == nil, "reading failed: %v", err)
	_, _ = s.DeleteSignIn(signInConn, tenantA, annActor)
	check(t, s.SaveSignIn(signInOf(tenantA, annActor, "again")) == nil, "signing in again failed")
	stale := read
	stale.Sealed, stale.ExpiresAt = "renewed", noon().Add(3*time.Hour)
	err = s.RenewSignIn(stale, read.Sealed)
	check(t, errors.Is(err, store.ErrNotFound), "renewing a replaced row must say the row read is gone, got %v", err)
	err = s.MarkNeedsSignIn(signInConn, tenantA, annActor, read.Sealed)
	check(t, errors.Is(err, store.ErrNotFound), "marking a replaced row must say the row read is gone, got %v", err)
	got, err := s.ReadSignIn(signInConn, tenantA, annActor)
	check(t, err == nil && got.Sealed == "again" && !got.NeedsSignIn && got.ExpiresAt.Equal(noon().Add(time.Hour)),
		"the new sign-in was changed: %+v, %v", got, err)
}

func cascade(t *testing.T, h SignInHarness) {
	t.Helper()
	s := h.Fresh(t)
	other := signInOf(tenantA, annActor, "x")
	other.Connection = "drive"
	for _, in := range []store.SignIn{
		signInOf(tenantA, annActor, "x"), signInOf(tenantA, bobActor, "y"), other,
		signInOf("tenant-b", annActor, "z"),
	} {
		check(t, s.SaveSignIn(in) == nil, "saving failed")
	}
	n, err := s.DeleteSignIns(signInConn, tenantA)
	check(t, n == 2 && err == nil, "removing a connection withdrew %d, %v", n, err)
	n, err = s.DeleteSignIns("", tenantA)
	check(t, n == 1 && err == nil, "erasing the tenant withdrew %d, %v", n, err)
	_, err = s.ReadSignIn(signInConn, "tenant-b", annActor)
	check(t, err == nil, "another tenant must keep its sign-in, got %v", err)
}

func paged(t *testing.T, h SignInHarness) {
	t.Helper()
	s := h.Fresh(t)
	for _, actor := range []string{"cat", annActor, bobActor} {
		check(t, s.SaveSignIn(signInOf(tenantA, actor, "x")) == nil, "saving failed")
	}
	check(t, s.SaveSignIn(signInOf("tenant-b", annActor, "x")) == nil, "saving failed")
	first, err := s.ListSignIns(signInConn, tenantA, "", 2)
	check(t, err == nil && len(first) == 2 && first[0].Actor == annActor && first[1].Actor == bobActor, "got %+v", first)
	rest, err := s.ListSignIns(signInConn, tenantA, bobActor, 2)
	check(t, err == nil && len(rest) == 1 && rest[0].Actor == "cat", "the next page gave %+v, %v", rest, err)
	counts, err := s.CountSignIns(tenantA)
	want := []store.SignInCount{{Connection: signInConn, People: 3}}
	check(t, err == nil && slices.Equal(counts, want), "the counts gave %+v, %v", counts, err)
}

// countedByState counts a connection with one good and one marked row, and one with only marked rows, beside the same
// connection of another tenant.
func countedByState(t *testing.T, h SignInHarness) {
	t.Helper()
	s := h.Fresh(t)
	emptied := signInOf(tenantA, annActor, "x")
	emptied.Connection = "drive"
	marked := signInOf(tenantA, bobActor, "y")
	for _, in := range []store.SignIn{
		signInOf(tenantA, annActor, "x"), marked, emptied, signInOf("tenant-b", annActor, "z"),
	} {
		check(t, s.SaveSignIn(in) == nil, "saving failed")
	}
	for _, in := range []store.SignIn{marked, emptied} {
		check(t, s.MarkNeedsSignIn(in.Connection, in.Tenant, in.Actor, in.Sealed) == nil, "marking failed")
	}
	counts, err := s.CountSignIns(tenantA)
	want := []store.SignInCount{{Connection: signInConn, People: 1}, {Connection: emptied.Connection, People: 0}}
	check(t, err == nil && slices.Equal(counts, want), "AC-63 the counts gave %+v, %v", counts, err)
}

func locked(t *testing.T, h SignInHarness) {
	t.Helper()
	s := h.Fresh(t)
	second := s
	if h.Second != nil {
		second = h.Second(t, s)
	}
	lease := noon().Add(time.Minute)
	var wins int
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i, on := range []store.SignIns{s, second} {
		wg.Go(func() {
			took, err := on.LockSignIn(signInConn, tenantA, annActor, []string{"a", "b"}[i], noon(), lease)
			mu.Lock()
			defer mu.Unlock()
			if took && err == nil {
				wins++
			}
		})
	}
	wg.Wait()
	check(t, wins == 1, "two handles took the lock %d times", wins)
	took, err := second.LockSignIn(signInConn, tenantA, annActor, "c", lease, lease.Add(time.Minute))
	check(t, took && err == nil, "a passed lease must be taken over, got %v, %v", took, err)
	check(t, s.UnlockSignIn(signInConn, tenantA, annActor, "a") == nil, "unlocking failed")
	took, _ = s.LockSignIn(signInConn, tenantA, annActor, "d", lease, lease.Add(time.Minute))
	check(t, !took, "a lock let go by an old holder must stay with the new one")
	check(t, second.UnlockSignIn(signInConn, tenantA, annActor, "c") == nil, "unlocking failed")
	took, _ = s.LockSignIn(signInConn, tenantA, annActor, "d", lease, lease.Add(time.Minute))
	check(t, took, "a lock let go must be free")
}

func restarted(t *testing.T, h SignInHarness) {
	t.Helper()
	s := h.Fresh(t)
	check(t, s.SaveSignIn(signInOf(tenantA, annActor, keptSeal)) == nil, "saving failed")
	again := h.Reopen(t, s)
	got, err := again.ReadSignIn(signInConn, tenantA, annActor)
	check(t, err == nil && got.Sealed == keptSeal, "after a restart got %+v, %v", got, err)
}
