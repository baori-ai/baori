package signin

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
)

type noVendor struct{ t *testing.T }

func (n noVendor) RoundTrip(*http.Request) (*http.Response, error) {
	n.t.Error("AC-57 a fakes sign-in must reach no vendor")
	return nil, errors.New("no vendor on fakes")
}

func fakesRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t)
	s, err := New(Config{
		Table: table(), Store: r.store, Key: memorytest.Derive(t, bytes.Repeat([]byte{5}, 32)).SignIn, Public: public,
		Network: func(string) http.RoundTripper { return noVendor{t} }, Now: r.clock.Now, Fakes: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	r.s = s
	return r
}

func TestAC57OnFakesASignInCompletesOnTheGuardPageWithNoVendorKeyOrClientID(t *testing.T) {
	r := fakesRig(t)
	link := r.link(calendar, ann)
	response, _ := r.serve(http.MethodPost, StartPath, url.Values{linkField: {link}})
	location := response.Header.Get("Location")
	if response.StatusCode != http.StatusSeeOther || !strings.HasPrefix(location, public+BackPath+"?") ||
		strings.Contains(location, "client_id") {
		t.Fatalf("AC-57 on fakes the start must go straight back to the guard page, got %q", location)
	}
	back, _ := url.Parse(location)
	response, text := r.serve(http.MethodGet, BackPath+"?"+back.RawQuery, nil)
	if response.StatusCode != http.StatusOK || !strings.Contains(text, "You are signed in to calendar") {
		t.Fatalf("AC-57 the fakes sign-in must complete on the guard page, got %d:\n%s", response.StatusCode, text)
	}
	keptOnlyForAnn(t, r)
}

func keptOnlyForAnn(t *testing.T, r *rig) {
	t.Helper()
	if _, err := r.row(calendar, ann); err != nil {
		t.Fatalf("AC-57 the fakes sign-in must be kept for ann: %v", err)
	}
	if _, err := r.row(calendar, bob); err == nil {
		t.Fatal("AC-57 bob never signed in")
	}
	done, err := r.s.Withdraw(context.Background(), calendar, memory.DefaultTenant, ann, ann)
	if err != nil || !done.Found || done.Revoke != RevokeNone {
		t.Fatalf("AC-57 a fakes withdrawal must revoke at no vendor, got %+v %v", done, err)
	}
	if exchanges, refreshes := r.o.Counts(); exchanges+refreshes != 0 {
		t.Fatalf("AC-57 the vendor must see nothing, saw %d exchanges", exchanges)
	}
}
