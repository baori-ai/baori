package server_test

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/server"
)

func userRoutesOn(t *testing.T, source *entries.Source) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "entries.json")
	if err := os.WriteFile(path, []byte(signedInRoutes), 0o600); err != nil {
		t.Fatal(err)
	}
	table, err := entries.NewSource(path).Read()
	if err != nil {
		t.Fatal(err)
	}
	source.Set(table)
}

func (s *consoleSite) read(path string, session *http.Cookie) (int, string) {
	s.t.Helper()
	response := s.send(http.MethodGet, path, nil, session)
	defer closeBody(response)
	body, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(body)
}

func TestAC28AnUnmappedConsoleSessionListsNothingAndIsToldPlainly(t *testing.T) {
	source := refundRoutes(t)
	s := newConsoleSite(t, func(options *server.Options) { options.Entries = source })
	runID := s.startRefund()
	s.engine.Wait()
	userRoutesOn(t, source)
	s.idp.subject = "00u-nobody"
	stranger := s.signIn()
	for _, path := range []string{"/api/approvals", "/api/outbox", "/api/runs", "/api/parked"} {
		status, body := s.read(path, stranger)
		if status != http.StatusForbidden || !strings.Contains(body, "approvers.json names no approver") ||
			strings.Contains(body, runID) {
			t.Errorf("%s for an unmapped person: got %d %s", path, status, body)
		}
	}
	for _, path := range []string{"/api/runs/" + runID, "/api/runs/" + runID + "/events"} {
		if status, body := s.read(path, stranger); status == http.StatusOK || strings.Contains(body, "refund") {
			t.Errorf("%s read by an unmapped person: got %d %s", path, status, body)
		}
	}
	if s.server.MayAgentAs(callers.Person{Kind: callers.KindUser, Issuer: "shop", Subject: "00u-nobody"}, "refund") ||
		!s.server.MayAgentAs(callers.Person{Kind: callers.KindUser, Issuer: "shop", Subject: "00u-sara"}, "refund") {
		t.Error("an agent's runs are open to a person by the kind of an agent's route, not by approvers.json")
	}
	s.idp.subject = ""
	sara := s.signIn()
	for _, path := range []string{"/api/approvals", "/api/runs"} {
		if status, body := s.read(path, sara); status != http.StatusOK || !strings.Contains(body, runID) {
			t.Errorf("%s for a mapped approver: got %d %s", path, status, body)
		}
	}
}
