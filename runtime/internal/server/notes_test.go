package server_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/server"
)

// notesKept is the agent's notes as the guard kept them, or the failure it was told to give.
type notesKept struct {
	text map[string]string
	err  error
}

func (n *notesKept) KeepNotes(_ context.Context, runID, text string) error {
	if n.err != nil {
		return n.err
	}
	n.text[runID] = text
	return nil
}

func TestAC11TheAgentKeepsItsNotesOnlyForARunItMayReach(t *testing.T) {
	expectStatusOf := func(s *site, path, body string, want int) {
		t.Helper()
		s.expectStatus(http.MethodPut, path, body, want)
	}
	plain := newSite(t)
	runID := plain.startRefund()
	plain.engine.Wait()
	expectStatusOf(plain, "/api/runs/"+runID+"/notes", "x", http.StatusNotFound)
	kept := &notesKept{text: map[string]string{}}
	s := newSiteWith(t, func(o *server.Options) { o.Notes = kept })
	runID = s.startRefund()
	s.engine.Wait()
	expectStatusOf(s, "/api/runs/"+runID+"/notes", "# Notes\nfound two orders", http.StatusNoContent)
	expect(t, "notes", kept.text[runID], "# Notes\nfound two orders")
	expectStatusOf(s, "/api/runs/run_none/notes", "x", http.StatusNotFound)
	expectStatusOf(s, "/api/runs/"+runID+"/notes", strings.Repeat("x", 1<<20+1), http.StatusRequestEntityTooLarge)
	kept.err = fmt.Errorf("the folder is gone")
	expectStatusOf(s, "/api/runs/"+runID+"/notes", "x", http.StatusInternalServerError)
}
