package signin

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

func TestAC29TwoGuardsOnOneStoreRefreshOnceAndTheWaiterReusesTheWinnersToken(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		old := r.signedIn(calendar, ann)
		other := r.service(table())
		r.clock.add(time.Hour)
		row := rowKey{calendar, tenant, ann}
		now := r.clock.Now()
		if took, _ := r.store.LockSignIn(calendar, tenant, ann, other.holder, now, now.Add(lease)); !took {
			t.Fatal("the other guard could not take the lock")
		}
		got := make(chan string, 1)
		go func() {
			token, _ := r.s.Token(context.Background(), calendar, tenant, ann)
			got <- token
		}()
		synctest.Wait()
		found, _ := r.row(calendar, ann)
		tokens, _ := other.open(row, found)
		winner, err := other.refresh(context.Background(), row, found, tokens)
		_ = r.store.UnlockSignIn(calendar, tenant, ann, other.holder)
		if token := <-got; err != nil || token != winner || token == old {
			t.Fatalf("the waiter got %q, want the winner's %q (%v)", token, winner, err)
		}
		if _, refreshes := r.o.Counts(); refreshes != 1 {
			t.Fatalf("two guards refreshed %d times", refreshes)
		}
		r.o.Close()
		synctest.Wait()
	})
}

func TestAC30ALockWhoseHolderDiedIsTakenOverAfterItsLease(t *testing.T) {
	r := newRig(t)
	old := r.signedIn(calendar, ann)
	r.clock.add(time.Hour)
	_, _ = r.store.LockSignIn(calendar, tenant, ann, "dead", r.clock.Now(), r.clock.Now().Add(lease))
	r.clock.add(lease)
	token, err := r.s.Token(context.Background(), calendar, tenant, ann)
	if _, refreshes := r.o.Counts(); err != nil || token == old || refreshes != 1 {
		t.Fatalf("the lease must pass to another run that refreshes once: %v, %d", err, refreshes)
	}
}

func TestAC31AC32ATokenIsReadForTheRunsTenantAndActorOnlyWithNoFallback(t *testing.T) {
	r := newRig(t)
	r.signedIn(calendar, bob)
	r.signedIn(drive, ann)
	for _, ask := range []struct{ tenant, actor string }{{"tenant-2", bob}, {tenant, ann}} {
		_, err := r.s.Token(context.Background(), calendar, ask.tenant, ask.actor)
		var refused *Refused
		if !errors.As(err, &refused) || refused.Actor != ask.actor || refused.Again {
			t.Fatalf("%+v must be refused for its own sign-in, got %v", ask, err)
		}
		sentence := err.Error()
		if !strings.Contains(sentence, "connection calendar needs "+ask.actor+" to sign in") ||
			!strings.Contains(sentence, public+StartPath+"?link=") || strings.Contains(sentence, "secret") {
			t.Fatalf("AC-51 AC-72 the sentence is %q", sentence)
		}
	}
	if calls := r.o.Calls(); len(calls) != 0 {
		t.Fatalf("a refused call reached the vendor: %v", calls)
	}
	installation := &Refused{Connection: drive, Actor: store.InstallationActor, Address: "a"}
	if !strings.Contains(installation.Error(), "needs this guard to sign in") {
		t.Fatalf("an installation refusal reads %q", installation.Error())
	}
}

func TestAC26ARenewAfterA401IsOnceAndATokenAlreadyRenewedIsReused(t *testing.T) {
	r := newRig(t)
	used := r.signedIn(calendar, ann)
	fresh, err := r.s.Renew(context.Background(), calendar, tenant, ann, used)
	if err != nil || fresh == used {
		t.Fatalf("a renew after a 401 gave %q, %v", fresh, err)
	}
	again, _ := r.s.Renew(context.Background(), calendar, tenant, ann, used)
	if _, refreshes := r.o.Counts(); again != fresh || refreshes != 1 {
		t.Fatalf("a second renew of the old token must reuse the new one, got %d refreshes", refreshes)
	}
	if _, err := r.s.Renew(context.Background(), calendar, tenant, bob, "x"); !errors.Is(err, ErrNeedsSignIn) {
		t.Fatalf("a renew with no sign-in gave %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r.s.locks.of(rowKey{calendar, tenant, ann}) <- struct{}{}
	if _, err := r.s.Renew(ctx, calendar, tenant, ann, fresh); !errors.Is(err, ErrTryAgain) {
		t.Fatalf("a renew that stops waiting gave %v", err)
	}
}

func TestAC10NoTokenOrVerifierIsKeptInClearInTheStoreFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "baori.db")
	kept, err := embedded.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	r := newRigOn(t, kept)
	address, _ := r.s.Start(r.link(calendar, ann))
	back := r.approve(address, ann, "")
	tokens := []string{back.Get("code")}
	r.s.Back(context.Background(), back)
	tokens = append(tokens, r.s.Secrets(calendar, tenant, ann)...)
	r.clock.add(time.Hour)
	_, _ = r.s.Token(context.Background(), calendar, tenant, ann)
	tokens = append(tokens, r.s.Secrets(calendar, tenant, ann)...)
	_, _ = r.s.Start(r.link(calendar, bob))
	_ = kept.Close()
	raw, _ := os.ReadFile(filepath.Clean(path))
	wal, _ := os.ReadFile(filepath.Clean(path + "-wal"))
	for _, token := range tokens {
		if token == "" || strings.Contains(string(raw)+string(wal), token) {
			t.Fatalf("the store file holds %q in clear", token)
		}
	}
	if strings.Contains(string(raw)+string(wal), r.o.Canary+"-") {
		t.Fatal("the store file holds a fixture value in clear")
	}
}
