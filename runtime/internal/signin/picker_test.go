package signin

import (
	"context"
	"crypto/rand"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func pickerTable(r *rig) {
	tab := table()
	picking := tab.Connections[drive]
	declared := *picking.SignIn
	declared.Picker = true
	picking.SignIn = &declared
	tab.Connections[drive] = picking
	r.s = r.service(tab)
}

func (r *rig) ticketOf(connection string) string {
	r.t.Helper()
	address, err := r.s.Start(r.link(connection, ann))
	if err != nil {
		r.t.Fatal(err)
	}
	back := r.approve(address, ann, "")
	_, text := r.serve(http.MethodGet, BackPath+"?"+back.Encode(), nil)
	_, after, found := strings.Cut(text, PickerPath+"?ticket=")
	if !found {
		return ""
	}
	ticket, _, _ := strings.Cut(after, `"`)
	return ticket
}

func TestAC54AC9ThePickerPageHoldsOnlyTheAccessTokenOnceForThePersonWhoSignedIn(t *testing.T) {
	r := newRig(t)
	pickerTable(r)
	ticket := r.ticketOf(drive)
	if ticket == "" {
		t.Fatal("the signed-in page must offer the Picker")
	}
	response, text := r.serve(http.MethodGet, PickerPath+"?ticket="+url.QueryEscape(ticket), nil)
	secrets := r.s.Secrets(drive, tenant, ann)
	if response.StatusCode != http.StatusOK || !strings.Contains(text, secrets[0]) {
		t.Fatalf("the Picker page must hold the access token, got %d", response.StatusCode)
	}
	if strings.Contains(text, secrets[1]) || strings.Contains(text, r.o.Secret) {
		t.Fatal("the refresh token or client secret reached the Picker page")
	}
	if !tight(response.Header) {
		t.Fatalf("the Picker page must be no-store with a tight policy, got %v", response.Header)
	}
	for _, other := range []string{ticket, "made-up"} {
		if again, _ := r.serve(http.MethodGet, PickerPath+"?ticket="+other, nil); again.StatusCode != http.StatusGone {
			t.Fatalf("a spent or unknown ticket must be refused, got %d", again.StatusCode)
		}
	}
}

func TestAC54NoPickerIsOfferedWhereNoneIsDeclaredAndAWithdrawnSignInGetsNoPage(t *testing.T) {
	r := newRig(t)
	if r.ticketOf(calendar) != "" {
		t.Fatal("a connection with no Picker must not offer one")
	}
	pickerTable(r)
	ticket := r.ticketOf(drive)
	if _, err := r.s.Withdraw(context.Background(), drive, tenant, ann, ann); err != nil {
		t.Fatal(err)
	}
	if response, _ := r.serve(http.MethodGet, PickerPath+"?ticket="+ticket, nil); response.StatusCode !=
		http.StatusBadRequest {
		t.Fatalf("a withdrawn sign-in must get no Picker page, got %d", response.StatusCode)
	}
	r.s.cfg.Random = &failing{}
	if r.s.pickerTicket(rowKey{drive, tenant, ann}) != "" {
		t.Fatal("no ticket without a random value")
	}
	broken := &broken{SignIns: r.store, fail: map[string]bool{"SavePending": true}}
	r.s.cfg.Store, r.s.cfg.Random = broken, rand.Reader
	if r.s.pickerTicket(rowKey{drive, tenant, ann}) != "" {
		t.Fatal("no ticket the store cannot keep")
	}
}

func tight(header http.Header) bool {
	policy := header.Get("Content-Security-Policy")
	return header.Get("Cache-Control") == "no-store" && strings.Contains(policy, "default-src 'none'") &&
		strings.Contains(policy, "frame-ancestors 'none'") && !strings.Contains(policy, "unsafe-eval")
}
