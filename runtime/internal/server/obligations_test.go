package server_test

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/server"
)

// denyFraming is the X-Frame-Options a full page keeps, so no page may be framed.
const denyFraming = "DENY"

// @obligation AC-12
// TestAC12APermissionRemovedWhileThePaneIsOpenFailsClosed signs a mapped approver in, then removes the person from
// approvers.json while the session lasts; the gate re-reads the live permission snapshot per request, so the next
// read and the next change both fail closed.
func TestAC12APermissionRemovedWhileThePaneIsOpenFailsClosed(t *testing.T) {
	s := newConsoleSite(t)
	session := s.signIn()
	status, _ := s.read("/api/approvals", session)
	if status != http.StatusOK {
		t.Fatalf("a mapped approver was refused the list: %d", status)
	}
	if err := os.WriteFile(s.people, []byte(`{"format":1,"people":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	status, body := s.read("/api/approvals", session)
	if status != http.StatusForbidden || !strings.Contains(body, notMappedWords) {
		t.Fatalf("the list after the permission was removed gave %d %s", status, body)
	}
	request := s.send(http.MethodPost, "/api/approvals/none", http.Header{
		originHeader: {consoleOrigin}, contentType: {jsonType},
	}, session)
	defer closeBody(request)
	if request.StatusCode != http.StatusForbidden {
		t.Fatalf("a change after the permission was removed gave %d", request.StatusCode)
	}
}

// @obligation AC-11
// TestAC11PaneFramingIsOnlyEgretsOriginWhileFullPagesStayDenied proves the pane route names only Egret's product
// origin in frame-ancestors and drops X-Frame-Options, while a full page keeps frame-ancestors none and DENY.
func TestAC11PaneFramingIsOnlyEgretsOriginWhileFullPagesStayDenied(t *testing.T) {
	const egret = "https://egret.example"
	s := newConsoleSite(t, func(options *server.Options) { options.PaneOrigin = egret })
	pane := s.send(http.MethodGet, server.PanePath, nil)
	defer closeBody(pane)
	policy := pane.Header.Get("Content-Security-Policy")
	if !strings.Contains(policy, "frame-ancestors "+egret) || pane.Header.Get("X-Frame-Options") != "" {
		t.Fatalf("the pane headers were %q and X-Frame-Options %q", policy, pane.Header.Get("X-Frame-Options"))
	}
	page := s.send(http.MethodGet, "/", nil)
	defer closeBody(page)
	if !strings.Contains(page.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") ||
		page.Header.Get("X-Frame-Options") != denyFraming {
		t.Fatalf("a full page weakened its framing: %q %q", page.Header.Get("Content-Security-Policy"),
			page.Header.Get("X-Frame-Options"))
	}
}
