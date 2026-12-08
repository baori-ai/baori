package signin

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	"github.com/baori-ai/baori/runtime/internal/store"
	storememory "github.com/baori-ai/baori/runtime/internal/store/memory"
)

var errBroken = errors.New("the store is broken")

// broken is a store whose named methods fail.
type broken struct {
	store.SignIns
	fail map[string]bool
}

func (b *broken) SavePending(p store.Pending) error {
	if b.fail["SavePending"+p.Kind] || b.fail["SavePending"] {
		return errBroken
	}
	return b.SignIns.SavePending(p)
}

func (b *broken) SaveSignIn(s store.SignIn) error {
	if b.fail["SaveSignIn"] {
		return errBroken
	}
	return b.SignIns.SaveSignIn(s)
}

func (b *broken) RenewSignIn(s store.SignIn, was string) error {
	if b.fail["SaveSignIn"] {
		return errBroken
	}
	return b.SignIns.RenewSignIn(s, was)
}

func (b *broken) ReadSignIn(connection, tenant, actor string) (store.SignIn, error) {
	if b.fail["ReadSignIn"] {
		return store.SignIn{}, errBroken
	}
	return b.SignIns.ReadSignIn(connection, tenant, actor)
}

func (b *broken) DeleteSignIn(connection, tenant, actor string) (bool, error) {
	if b.fail["DeleteSignIn"] {
		return false, errBroken
	}
	return b.SignIns.DeleteSignIn(connection, tenant, actor)
}

func brokenRig(t *testing.T) (*rig, *broken) {
	t.Helper()
	kept := &broken{SignIns: storememory.NewSignIns(), fail: map[string]bool{}}
	return newRigOn(t, kept), kept
}

// failing reads give out bytes until their allowance runs out.
type failing struct {
	left int
}

func (f *failing) Read(p []byte) (int, error) {
	if f.left <= 0 {
		return 0, io.ErrUnexpectedEOF
	}
	n := min(len(p), f.left)
	f.left -= n
	return n, nil
}

func TestNewRefusesABadKeyAndAFailingRandomSource(t *testing.T) {
	if _, err := New(Config{Key: []byte("short")}); err == nil {
		t.Fatal("a short key must be refused")
	}
	key := memorytest.Derive(t, bytes.Repeat([]byte{3}, 32)).SignIn
	if _, err := New(Config{Key: key, Random: &failing{}}); err == nil {
		t.Fatal("a random source that fails must be refused")
	}
	s, err := New(Config{Key: key, Table: table(), Store: storememory.NewSignIns()})
	if err != nil || s.cfg.Env("X") != "" || s.cfg.Now().IsZero() {
		t.Fatalf("defaults must be set, got %v", err)
	}
	s.cfg.Record(Event{})
	s.cfg.Random = &failing{}
	if _, err := s.MintLink(calendar, tenant, ann); err == nil {
		t.Fatal("a link needs a random value")
	}
	if _, err := s.Token(context.Background(), calendar, tenant, ann); !errors.Is(err, ErrNeedsSignIn) {
		t.Fatalf("a refusal with no link must still be a refusal, got %v", err)
	}
}

func TestStartFailsCleanlyWhenARandomValueOrTheStoreFails(t *testing.T) {
	for _, allowance := range []int{0, 24} {
		r := newRig(t)
		link := r.link(calendar, ann)
		r.s.cfg.Random = &failing{left: allowance}
		if _, err := r.s.Start(link); err == nil {
			t.Fatalf("a start with %d random bytes left must fail", allowance)
		}
	}
	r, kept := brokenRig(t)
	link := r.link(calendar, ann)
	kept.fail["SavePending"+store.PendingState] = true
	if _, err := r.s.Start(link); !errors.Is(err, errBroken) {
		t.Fatalf("a start whose state is not kept must fail, got %v", err)
	}
	kept.fail["SavePending"] = true
	if _, err := r.s.MintLink(calendar, tenant, ann); !errors.Is(err, errBroken) {
		t.Fatalf("a link that is not kept must fail, got %v", err)
	}
}

func TestAC24ASignInTheStoreCannotKeepIsRefusedAndNothingIsStored(t *testing.T) {
	r, kept := brokenRig(t)
	kept.fail["SaveSignIn"] = true
	if got := r.signIn(calendar, ann); got.Kind != outcomeRefused {
		t.Fatalf("want refused, got %s", got.Kind)
	}
	if _, err := r.row(calendar, ann); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("nothing must be stored")
	}
}

func TestCustodyPassesStoreFailuresOnAndHidesAnUnopenableRow(t *testing.T) {
	r, kept := brokenRig(t)
	r.signedIn(calendar, ann)
	kept.fail["ReadSignIn"] = true
	ctx := context.Background()
	if _, err := r.s.Token(ctx, calendar, tenant, ann); !errors.Is(err, errBroken) {
		t.Fatalf("Token gave %v", err)
	}
	if _, err := r.s.Renew(ctx, calendar, tenant, ann, "x"); !errors.Is(err, errBroken) {
		t.Fatalf("Renew gave %v", err)
	}
	if _, err := r.s.Withdraw(ctx, calendar, tenant, ann, ann); !errors.Is(err, errBroken) {
		t.Fatalf("Withdraw gave %v", err)
	}
	if r.s.Secrets(calendar, tenant, ann) != nil {
		t.Fatal("a row that cannot be read has no secrets")
	}
	kept.fail["ReadSignIn"] = false
	row, _ := r.row(calendar, ann)
	row.Sealed = "not sealed"
	_ = r.store.SaveSignIn(row)
	if _, err := r.s.Token(ctx, calendar, tenant, ann); err == nil || r.s.Secrets(calendar, tenant, ann) != nil {
		t.Fatalf("a row that does not open must refuse, got %v", err)
	}
	if _, err := r.s.Renew(ctx, calendar, tenant, ann, "x"); err == nil {
		t.Fatal("a row that does not open must not renew")
	}
}

func TestWithdrawalTheStoreCannotDeleteSaysSo(t *testing.T) {
	r, kept := brokenRig(t)
	r.signedIn(calendar, ann)
	kept.fail["DeleteSignIn"] = true
	response, text := r.serve(http.MethodPost, WithdrawPath, url.Values{linkField: {r.link(calendar, ann)}})
	if response.StatusCode != http.StatusInternalServerError || !strings.Contains(text, "did not complete") {
		t.Fatalf("want the failure page, got %d", response.StatusCode)
	}
}

func TestARenewalThatCannotBeKeptFailsAndANeedsSignInRowRefusesAgain(t *testing.T) {
	r, kept := brokenRig(t)
	used := r.signedIn(calendar, ann)
	kept.fail["SaveSignIn"] = true
	if _, err := r.s.Renew(context.Background(), calendar, tenant, ann, used); !errors.Is(err, errBroken) {
		t.Fatalf("want the store failure, got %v", err)
	}
	kept.fail["SaveSignIn"] = false
	read, _ := r.row(calendar, ann)
	_ = r.store.MarkNeedsSignIn(calendar, tenant, ann, read.Sealed)
	var refused *Refused
	if _, err := r.s.Renew(context.Background(), calendar, tenant, ann, used); !errors.As(err, &refused) ||
		!refused.Again {
		t.Fatalf("want a sign-in-again refusal, got %v", err)
	}
	installation := &Refused{Connection: drive, Actor: store.InstallationActor, Address: public, Again: true}
	if !strings.Contains(installation.Error(), "needs this guard to sign in again") {
		t.Fatalf("got %q", installation.Error())
	}
	if err := r.s.Refuse(drive, tenant, ann); !strings.Contains(err.Error(), "this guard") {
		t.Fatalf("an installation refusal names the guard, got %v", err)
	}
}

func TestAWaitOnAnotherGuardsLockStopsWithTheCallersContext(t *testing.T) {
	r := newRig(t)
	used := r.signedIn(calendar, ann)
	took, err := r.store.LockSignIn(calendar, tenant, ann, "another guard", r.clock.Now(), r.clock.Now().Add(lease))
	if err != nil || !took {
		t.Fatal("the other guard must hold the lock")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.s.Renew(ctx, calendar, tenant, ann, used); !errors.Is(err, ErrTryAgain) {
		t.Fatalf("want try again, got %v", err)
	}
}

func TestAC63AC45VendorEdgesAreReducedToACodeOrAFenceSentence(t *testing.T) {
	if got := refusedWith([]byte(`{"error":"Not A Code <b>"}`)); got.code != "unknown" ||
		got.Error() != "the vendor refused it (unknown)" {
		t.Fatalf("got %v", got)
	}
	if !errors.Is(unwrapFence(context.DeadlineExceeded), context.DeadlineExceeded) {
		t.Fatal("a timeout stays a timeout")
	}
	if got := unwrapFence(errors.New("refused by the fence: secret detail")); got.Error() != "refused by the fence" {
		t.Fatalf("got %v", got)
	}
}

func TestAC63ATokenAddressOffTheHostsIsRefusedByTheFence(t *testing.T) {
	r := newRig(t)
	tab := table()
	outside := tab.Connections[calendar]
	moved := *outside.SignIn
	moved.Token, moved.Authorize = "https://elsewhere.test/token", "https://elsewhere.test/auth?x=1"
	outside.SignIn, outside.Live = &moved, &connections.Live{Timeout: "5s"}
	tab.Connections[calendar] = outside
	r.s = r.service(tab)
	if r.s.timeout(calendar) != 5*time.Second {
		t.Fatal("the declared timeout must bound a token request")
	}
	address, err := r.s.Start(r.link(calendar, ann))
	if err != nil || !strings.Contains(address, "auth?x=1&") {
		t.Fatalf("a query in the authorize address is kept, got %q %v", address, err)
	}
	if _, err := r.s.tokens(context.Background(), calendar, url.Values{}); err == nil ||
		!errors.Is(err, errUnreachable) {
		t.Fatalf("AC-63 the fence must refuse a token address off the hosts, got %v", err)
	}
	if _, err := r.s.post(context.Background(), calendar, "https://bad\x7f", url.Values{}); err == nil {
		t.Fatal("an address that cannot be used is refused")
	}
	if r.s.setting(calendar, "unknown") != "" || missing([]string{readScope}, "", false) != nil {
		t.Fatal("an unset setting is empty and an answer with no scope grants all")
	}
}
