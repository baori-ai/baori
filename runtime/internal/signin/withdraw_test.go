package signin

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func TestAC7AC39APersonWithdrawsOnTheirPageAndTheNextCallIsRefused(t *testing.T) {
	r := newRig(t)
	r.signedIn(calendar, ann)
	refresh := r.s.Secrets(calendar, tenant, ann)[1]
	response, text := r.serve(http.MethodPost, WithdrawPath, url.Values{linkField: {r.link(calendar, ann)}})
	if response.StatusCode != http.StatusOK || !strings.Contains(text, "You are signed out of calendar") {
		t.Fatalf("the withdrawal page gave %d:\n%s", response.StatusCode, text)
	}
	if !slices.Equal(r.o.Revoked(), []string{refresh}) {
		t.Fatalf("the vendor revoke must be called once, got %d", len(r.o.Revoked()))
	}
	if _, err := r.row(calendar, ann); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("AC-66 the row must be gone")
	}
	if _, err := r.s.Token(context.Background(), calendar, tenant, ann); !errors.Is(err, ErrNeedsSignIn) {
		t.Fatalf("the next call gave %v", err)
	}
}

func TestAC40AC41AC42TheOwnerWithdrawsAnyoneAndAFailedRevokeStillDeletes(t *testing.T) {
	r := newRig(t)
	r.signedIn(calendar, ann)
	r.signedIn(calendar, bob)
	response, _ := r.serve(http.MethodPost, WithdrawPath, url.Values{linkField: {"not-a-link"}})
	if response.StatusCode != 410 {
		t.Fatalf("AC-41 a withdrawal with no link of B's must be refused, got %d", response.StatusCode)
	}
	if _, err := r.row(calendar, bob); err != nil {
		t.Fatal("AC-41 B's row must stay")
	}
	r.o.Set(func(s *vendortest.OAuthScript) { s.Down = true })
	done, err := r.s.Withdraw(context.Background(), calendar, tenant, bob, "owner")
	if err != nil || !done.Found || done.Revoke != RevokeUnreachable {
		t.Fatalf("AC-42 a failed revoke gave %+v, %v", done, err)
	}
	if _, err := r.row(calendar, bob); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("AC-42 the row must be deleted anyway")
	}
	_, text := r.serve(http.MethodPost, WithdrawPath, url.Values{linkField: {r.link(calendar, ann)}})
	if !strings.Contains(text, "could not be reached to revoke") {
		t.Fatalf("the page must say the vendor could not be reached:\n%s", text)
	}
	none, _ := r.s.Withdraw(context.Background(), calendar, tenant, "cat", "owner")
	if none.Found {
		t.Fatal("a withdrawal of no sign-in found one")
	}
}

func TestAC43RemovingAConnectionOrErasingATenantWithdrawsEverySignIn(t *testing.T) {
	r := newRig(t)
	r.signedIn(calendar, ann)
	r.signedIn(calendar, bob)
	r.signedIn(drive, ann)
	if n, err := r.s.WithdrawAll(context.Background(), calendar, tenant, "owner"); err != nil || n != 2 {
		t.Fatalf("removing the connection withdrew %d, %v", n, err)
	}
	if n, _ := r.s.WithdrawAll(context.Background(), "", tenant, "owner"); n != 1 {
		t.Fatalf("erasing the tenant withdrew %d", n)
	}
	eventsNameWhoWhoseAndWhen(t, r)
}

func TestAC66ARemovedConnectionWithOnlyMarkedRowsIsCleanedUpOnce(t *testing.T) {
	r := newRig(t)
	r.signedIn(calendar, ann)
	row, err := r.row(calendar, ann)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.store.MarkNeedsSignIn(calendar, tenant, ann, row.Sealed); err != nil {
		t.Fatal(err)
	}
	kept := table()
	delete(kept.Connections, calendar)
	r.s = r.service(kept)
	r.ownerAnswers("counts", `{}`, `{"connection":"calendar","people":0}`, nil)
	if gone := r.s.Prune(context.Background(), tenant, "owner"); gone != 1 {
		t.Fatalf("AC-66 the first clean-up removed %d rows, want 1", gone)
	}
	if _, err := r.row(calendar, ann); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("AC-66 the marked row must be gone, got %v", err)
	}
	r.ownerAnswers("counts", `{}`, `{"counts":[]}`, nil)
	if gone := r.s.Prune(context.Background(), tenant, "owner"); gone != 0 {
		t.Fatalf("AC-66 the second clean-up removed %d rows, want none", gone)
	}
}

func eventsNameWhoWhoseAndWhen(t *testing.T, r *rig) {
	t.Helper()
	kinds := map[string]int{}
	for _, e := range r.events {
		kinds[e.Kind]++
		if e.Kind == "withdrawn" && (e.Who != "owner" || e.Whose == "" || e.At.IsZero()) {
			t.Fatalf("AC-44 the event must name who, whose and when: %+v", e)
		}
	}
	if kinds["withdrawn"] != 3 || kinds["signed-in"] != 3 {
		t.Fatalf("AC-44 the events were %v", kinds)
	}
}

func TestAC66AWithdrawalDuringARefreshInFlightStaysWithdrawn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.signedIn(calendar, ann)
		hold := make(chan struct{})
		r.o.Set(func(s *vendortest.OAuthScript) { s.Hold = hold })
		r.clock.add(time.Hour)
		var err error
		done := make(chan struct{})
		go func() {
			defer close(done)
			_, err = r.s.Token(context.Background(), calendar, tenant, ann)
		}()
		synctest.Wait()
		if _, werr := r.s.Withdraw(context.Background(), calendar, tenant, ann, ann); werr != nil {
			t.Fatal(werr)
		}
		close(hold)
		<-done
		if _, read := r.row(calendar, ann); !errors.Is(read, store.ErrNotFound) {
			t.Fatal("a refresh in flight brought back a withdrawn sign-in")
		}
		var refused *Refused
		if !errors.As(err, &refused) || refused.Again {
			t.Fatalf("the call in flight must be refused with the sign-in sentence, got %v", err)
		}
		r.o.Close()
		synctest.Wait()
	})
}

func TestAC42ThePageSaysWhenTheToolOffersNoRevokeOrTheCopyCouldNotBeRead(t *testing.T) {
	r := newRig(t)
	r.signedIn(calendar, ann)
	_ = r.store.SaveSignIn(store.SignIn{Connection: calendar, Tenant: tenant, Actor: bob, Sealed: "not sealed"})
	_, text := r.serve(http.MethodPost, WithdrawPath, url.Values{linkField: {r.link(calendar, bob)}})
	if !strings.Contains(text, "could not read its copy") || strings.Contains(text, "offers no way") {
		t.Fatalf("a copy that does not open is not a tool with no revoke:\n%s", text)
	}
	tab := table()
	plain := tab.Connections[calendar]
	declared := *plain.SignIn
	declared.Revoke, plain.SignIn = "", &declared
	tab.Connections[calendar] = plain
	r.s = r.service(tab)
	_, text = r.serve(http.MethodPost, WithdrawPath, url.Values{linkField: {r.link(calendar, ann)}})
	if !strings.Contains(text, "offers no way for the guard to revoke") || len(r.o.Revoked()) != 0 {
		t.Fatalf("AC-42 the page must say the tool offers no revoke:\n%s", text)
	}
}
