package signin

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/events"
)

func (r *rig) callAs(ctx context.Context) error {
	r.t.Helper()
	tenantOf, actor := connector.ActorOf(ctx)
	token, err := r.s.Token(ctx, calendar, tenantOf, actor)
	if err != nil {
		return err
	}
	request, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+vendorHost+"/events?actor=bob", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := r.client().Do(request)
	if err == nil {
		_ = response.Body.Close()
	}
	return err
}

func TestAC6ActorANeverUsesBsTokenEvenWhenAnInputNamesB(t *testing.T) {
	r := newRig(t)
	r.signedIn(calendar, keyOf(bob))
	r.signedIn(calendar, keyOf(ann))
	asAnn := connector.WithActor(context.Background(), events.Actor{Kind: events.ActorKey, Name: ann})
	if err := r.callAs(asAnn); err != nil {
		t.Fatal(err)
	}
	if calls := r.o.Calls(); !slices.Equal(calls, []string{keyOf(ann)}) {
		t.Fatalf("the vendor saw the tokens of %v, want ann's only", calls)
	}
	err := r.callAs(connector.WithActor(context.Background(), events.Actor{Kind: events.ActorKey, Name: "cat"}))
	if !errors.Is(err, ErrNeedsSignIn) || slices.Contains(r.o.Calls(), keyOf(bob)) {
		t.Fatalf("AC-32 a person not signed in must be refused, never given another's token: %v", err)
	}
}

func noOne(t *testing.T, err error) {
	t.Helper()
	var refused *Refused
	if !errors.Is(err, ErrNeedsSignIn) || errors.As(err, &refused) || !strings.Contains(err.Error(), "has no person") {
		t.Fatalf("got %v, want the no-person sentence and no address", err)
	}
}

func keyOf(name string) string {
	return events.Actor{Kind: events.ActorKey, Name: name}.Subject()
}

func TestAC6ARunWithNoPersonNeverSelectsOrMintsAPersonalSignIn(t *testing.T) {
	r := newRig(t)
	r.signedIn(calendar, keyOf(ann))
	for _, actor := range []events.Actor{
		{Kind: events.ActorSystem, Name: ann}, {Kind: events.ActorDev}, {Kind: events.ActorNone}, {},
	} {
		noOne(t, r.callAs(connector.WithActor(context.Background(), actor)))
	}
	_, err := r.s.MintLink(calendar, tenant, "")
	noOne(t, err)
	if _, err := r.s.Renew(context.Background(), calendar, tenant, "", "x"); !errors.Is(err, ErrNeedsSignIn) {
		t.Fatalf("a renewal for no one gave %v", err)
	}
	if calls := r.o.Calls(); len(calls) != 0 {
		t.Fatalf("the vendor was called with %v", calls)
	}
	if _, err := r.s.Token(context.Background(), drive, tenant, ""); err != nil && !errors.As(err, new(*Refused)) {
		t.Fatalf("an installation sign-in keeps its fixed actor for any run, got %v", err)
	}
}

func TestAC6ActorsOfTwoKindsWithOneNameNeverShareARow(t *testing.T) {
	r := newRig(t)
	r.signedIn(calendar, keyOf(ann))
	if _, err := r.s.Token(context.Background(), calendar, tenant, ann); !errors.As(err, new(*Refused)) {
		t.Fatalf("a bare name must not reach the person's row, got %v", err)
	}
	if got := (events.Actor{Kind: events.ActorSystem, Name: ann}).Subject(); got != "" {
		t.Fatalf("a system actor gave the subject %q", got)
	}
	if got := events.SubjectName(keyOf(ann)); got != ann {
		t.Fatalf("the person is shown as %q", got)
	}
}
