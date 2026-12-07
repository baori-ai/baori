package peers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

// @obligation AC-04
// TestAC04APeerReplyIsNeverServedAsHTML proves a reply whose front door named no type goes out with nosniff as JSON,
// and a type the front door named is kept.
func TestAC04APeerReplyIsNeverServedAsHTML(t *testing.T) {
	p := newPair(t, &counting{}, quiet())
	for named, want := range map[string]string{"": "application/json", "text/csv": "text/csv"} {
		header := http.Header{}
		if named != "" {
			header.Set("Content-Type", named)
		}
		answered := httptest.NewRecorder()
		p.callee.reply(answered, egret.Signature{}, http.StatusOK, header, []byte("<b>x</b>"))
		if got := answered.Header().Get("Content-Type"); got != want {
			t.Fatalf("a reply typed %q went out as %q", named, got)
		}
		if answered.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("a reply typed %q went out without nosniff", named)
		}
	}
}
