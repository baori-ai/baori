package board_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/brain/board"
	"github.com/baori-ai/baori/runtime/internal/brain/braintest"
)

// @obligation AC-106
// TestStatusCarriesNoBusinessContent proves AC-106: installed, version, health codes and counts only.
func TestStatusCarriesNoBusinessContent(t *testing.T) {
	const canary = "CANARY-9f3a"
	p := braintest.NewPicture(braintest.Settings())
	agent := &brain.Holder{Kind: brain.HolderAgent, Name: canary}
	h := happening(shape{canary, canary, signup, fresh, "", agent},
		brain.Key{Tool: canary, Name: "email", Value: canary})
	h.What = canary
	if _, err := p.File(context.Background(), "acme", h); err != nil {
		t.Fatal(err)
	}
	queued := h
	queued.SourceID = canary + "-queued"
	if _, err := p.Queue(context.Background(), "acme", []brain.Happening{queued}); err != nil {
		t.Fatal(err)
	}
	w := serve(t, p, noon().Add(9*24*time.Hour), "/api/brain/status")
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), canary) {
		t.Fatalf("the status must carry no canary: %d %s", w.Code, w.Body)
	}
	got := decode[board.Status](t, w)
	health := []board.Health{
		{Code: board.CodeQueued, Count: 1}, {Code: board.CodeUnhandled, Count: 1}, {Code: board.CodeStuck, Count: 1},
	}
	counts := board.Counts{Things: 1, Stuck: 1, Unhandled: 1, Queued: 1}
	if !got.Installed || got.Version != "1.2.3" || got.Counts != counts || !slices.Equal(got.Health, health) {
		t.Fatalf("the status was %+v", got)
	}
}

func TestAHealthyPictureHasNoHealthCodes(t *testing.T) {
	got := decode[board.Status](t, serve(t, braintest.NewPicture(braintest.Settings()), noon(), "/api/brain/status"))
	if len(got.Health) != 0 || got.Health == nil || got.Counts != (board.Counts{}) {
		t.Fatalf("a healthy picture gave %+v", got)
	}
}

func TestAnUnreadablePictureIsOneCodeAndNoDetail(t *testing.T) {
	w := serve(t, broken{Picture: braintest.NewPicture(braintest.Settings()), measures: true}, noon(), "/api/brain/status")
	got := decode[board.Status](t, w)
	only := []board.Health{{Code: board.CodeUnreadable, Count: 1}}
	if strings.Contains(w.Body.String(), "secret-detail") || !slices.Equal(got.Health, only) || !got.Installed {
		t.Fatalf("an unreadable picture gave %s", w.Body)
	}
}
