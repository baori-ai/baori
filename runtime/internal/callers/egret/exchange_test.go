package egret_test

import (
	"html"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/callers/console"
	"github.com/baori-ai/baori/runtime/internal/callers/egret"
)

// @obligation AC-49
// TestJWSSignInEndsOnAFreshSignIn has a console sign-in started before the cutover reach the runtime with a JWS
// identity statement: the page is the plain refused page, it shows the jws-refused sentence and a link that starts a
// fresh sign-in, it never redirects, so it is neither blank nor a loop, and no session is made.
func TestJWSSignInEndsOnAFreshSignIn(t *testing.T) {
	w := newWorld(t)
	w.egret.jws = true
	page := w.signIn(newBrowser(), console.StartPath)
	body := page.Body.String()
	if !signedInAgain(page) || page.Header().Get("Location") != "" {
		t.Fatalf("a JWS sign-in did not end on the refused page: %d %s", page.Code, page.Header().Get("Location"))
	}
	sentence := html.EscapeString((egret.Refusal{Code: egret.CodeJWSRefused}).Sentence())
	if !strings.Contains(body, sentence) {
		t.Fatalf("the refused page does not say the jws-refused sentence: %s", body)
	}
	if !strings.Contains(body, `href="`+console.StartPath+`"`) {
		t.Fatalf("the refused page has no link to a fresh sign-in: %s", body)
	}
	if w.sessionRows() != 0 {
		t.Fatal("a JWS sign-in made a session")
	}
}
