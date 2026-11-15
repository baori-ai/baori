package vendortest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func grantRequest(id, secret, token string) *http.Request {
	r := httptest.NewRequestWithContext(context.Background(), http.MethodDelete, "/applications/"+id+"/grant",
		strings.NewReader(`{"access_token":"`+token+`"}`))
	r.SetPathValue("client", id)
	r.SetBasicAuth(id, secret)
	return r
}

func TestAC22TheGrantRevokeChecksClientBasicAuthAndKnowsOnlyItsOwnTokens(t *testing.T) {
	o := NewOAuth("api.github.com")
	defer o.Close()
	o.access["known"] = "ann"
	cases := []struct {
		r    *http.Request
		want int
	}{
		{grantRequest("client-id", o.Secret, "unknown"), http.StatusNotFound},
		{grantRequest("client-id", o.Secret, "known"), http.StatusNoContent},
		{grantRequest("client-id", "wrong", "known"), http.StatusUnauthorized},
	}
	for _, c := range cases {
		w := httptest.NewRecorder()
		o.revokeGrant(w, c.r)
		if w.Code != c.want {
			t.Errorf("got %d, want %d", w.Code, c.want)
		}
	}
	o.Set(func(s *OAuthScript) { s.Down = true })
	w := httptest.NewRecorder()
	o.revokeGrant(w, grantRequest("client-id", o.Secret, "known"))
	if w.Code != http.StatusServiceUnavailable || len(o.Revoked()) != 4 {
		t.Errorf("a down grant revoke gave %d after %d revokes", w.Code, len(o.Revoked()))
	}
}

func TestAC22ACommaScopeAnswerJoinsTheGrantedScopesWithCommas(t *testing.T) {
	o := NewOAuth("github.com")
	defer o.Close()
	w := httptest.NewRecorder()
	o.answer(w, "ann", "", []string{"repo", "read:user"}, OAuthScript{CommaScope: true})
	if !strings.Contains(w.Body.String(), `"scope":"repo,read:user"`) {
		t.Errorf("the answer was %s", w.Body.String())
	}
}
