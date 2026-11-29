package signin

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const sam = "api-key:sam"

// fakesSignIn signs a person in on fakes through the guard's own start and back pages, as the sign-in link does.
func fakesSignIn(t *testing.T, r *rig, connection, actor string) {
	t.Helper()
	response, _ := r.serve(http.MethodPost, StartPath, url.Values{linkField: {r.link(connection, actor)}})
	back, err := url.Parse(response.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	response, text := r.serve(http.MethodGet, BackPath+"?"+back.RawQuery, nil)
	if response.StatusCode != http.StatusOK || !strings.Contains(text, "You are signed in to "+connection) {
		t.Fatalf("the fakes sign-in did not complete, got %d:\n%s", response.StatusCode, text)
	}
}

func withdraw(t *testing.T, r *rig, connection, actor string) {
	t.Helper()
	done, err := r.s.Withdraw(context.Background(), connection, memory.DefaultTenant, actor, "dev")
	if err != nil || !done.Found {
		t.Fatalf("the withdrawal must find the sign-in, got %+v %v", done, err)
	}
}

// @obligation AC-21
func TestAC21F9OnFakesAWithdrawalKeepsTheRowMarkedAndHeldAsksToSignInAgain(t *testing.T) {
	r := fakesRig(t)
	fakesSignIn(t, r, calendar, sam)
	if err := r.s.Held(calendar, memory.DefaultTenant, sam); err != nil {
		t.Fatalf("AC-21 a signed-in person passes, got %v", err)
	}
	withdraw(t, r, calendar, sam)
	row, err := r.row(calendar, sam)
	if err != nil || !row.NeedsSignIn {
		t.Fatalf("AC-21 on fakes the withdrawn row stays, marked needs-sign-in, got %+v %v", row, err)
	}
	refused := r.s.Held(calendar, memory.DefaultTenant, sam)
	var asked *Refused
	if !errors.As(refused, &asked) || !errors.Is(refused, ErrNeedsSignIn) {
		t.Fatalf("AC-21 a withdrawn person is refused with a sign-in sentence, got %v", refused)
	}
	want := "connection calendar needs sam to sign in again, because the sign-in was withdrawn: open " +
		public + StartPath + "?link="
	if sentence := refused.Error(); !strings.HasPrefix(sentence, want) ||
		!strings.HasSuffix(sentence, ", then start the run again") {
		t.Fatalf("AC-21 got %q, want the fakes sentence naming sam and an address", sentence)
	}
	if state := r.s.StateOf(calendar, memory.DefaultTenant, sam); state.State != StateNeeds {
		t.Fatalf("AC-21 the withdrawn person shows as needs sign-in, got %+v", state)
	}
	fakesSignIn(t, r, calendar, sam)
	if err := r.s.Held(calendar, memory.DefaultTenant, sam); err != nil {
		t.Fatalf("AC-21 signing in again clears the mark, got %v", err)
	}
}

// @obligation AC-21
func TestAC21F9OnFakesNoRowNoPersonAndAConnectionNotTheEndUsersPassHeld(t *testing.T) {
	r := fakesRig(t)
	if err := r.s.Held(calendar, memory.DefaultTenant, ann); err != nil {
		t.Fatalf("AC-21 a person who never signed in still runs as today, got %v", err)
	}
	if err := r.s.Held(calendar, memory.DefaultTenant, ""); err != nil {
		t.Fatalf("AC-21 a run with no person passes, so the worker keeps its own sentence, got %v", err)
	}
	fakesSignIn(t, r, drive, sam)
	withdraw(t, r, drive, store.InstallationActor)
	if err := r.s.Held(drive, memory.DefaultTenant, sam); err != nil {
		t.Fatalf("AC-21 a connection that is not the end user's passes, got %v", err)
	}
}

// @obligation AC-21
func TestAC21F9LiveWithdrawStillDeletesTheRow(t *testing.T) {
	r := newRig(t)
	if outcome := r.signIn(calendar, ann); outcome.Kind != outcomeSignedIn {
		t.Fatalf("the live sign-in did not complete: %+v", outcome)
	}
	withdraw(t, r, calendar, ann)
	if _, err := r.row(calendar, ann); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("AC-21 a live withdrawal deletes the row, got %v", err)
	}
}

// @obligation AC-21
func TestAC21F9OnFakesWithdrawAllStillDeletesEveryRow(t *testing.T) {
	r := fakesRig(t)
	fakesSignIn(t, r, calendar, sam)
	fakesSignIn(t, r, calendar, ann)
	count, err := r.s.WithdrawAll(context.Background(), calendar, memory.DefaultTenant, "dev")
	if err != nil || count != 2 {
		t.Fatalf("AC-21 WithdrawAll counts each sign-in once, got %d %v", count, err)
	}
	if _, err := r.row(calendar, sam); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("AC-21 WithdrawAll keeps deleting on fakes, got %v", err)
	}
}
