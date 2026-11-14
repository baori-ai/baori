package signin

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connector"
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
	r.signedIn(calendar, bob)
	r.signedIn(calendar, ann)
	if err := r.callAs(connector.WithActor(context.Background(), ann)); err != nil {
		t.Fatal(err)
	}
	if calls := r.o.Calls(); !slices.Equal(calls, []string{ann}) {
		t.Fatalf("the vendor saw the tokens of %v, want ann's only", calls)
	}
	err := r.callAs(connector.WithActor(context.Background(), "cat"))
	if !errors.Is(err, ErrNeedsSignIn) || slices.Contains(r.o.Calls(), bob) {
		t.Fatalf("AC-32 a person not signed in must be refused, never given another's token: %v", err)
	}
}
