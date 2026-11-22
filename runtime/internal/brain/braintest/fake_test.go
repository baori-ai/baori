package braintest_test

import (
	"context"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/brain/braintest"
)

// @obligation AC-6
// TestBrainFakePassesConformance runs the one picture suite against the in-memory Picture.
func TestBrainFakePassesConformance(t *testing.T) {
	braintest.Run(t, braintest.Harness{
		Fresh: func(_ *testing.T, settings brain.Settings) brain.Picture { return braintest.NewPicture(settings) },
	})
}

// @obligation AC-6
// TestTheFakeRefusesForgedCursorsAndParksWhatItNeverQueued reads the edges the suite does not reach.
func TestTheFakeRefusesForgedCursorsAndParksWhatItNeverQueued(t *testing.T) {
	ctx, p := context.Background(), braintest.NewPicture(braintest.Settings())
	if _, _, err := p.Take(ctx, "acme", "x", 0); err == nil {
		t.Error("a forged take cursor was read")
	}
	if _, _, err := p.Things(ctx, "acme", brain.Query{Cursor: "x"}); err == nil {
		t.Error("a forged things cursor was read")
	}
	if _, found, _ := p.Thing(ctx, "acme", "none"); found {
		t.Error("a thing never filed was found")
	}
	if err := p.Park(ctx, "acme", brain.Happening{Tool: "t", SourceID: "s"}, nil); err != nil {
		t.Fatal(err)
	}
	if page, _, _ := p.Take(ctx, "acme", "", 0); len(page) != 0 {
		t.Error("a parked happening was taken")
	}
	filed, err := p.File(ctx, "acme", brain.Happening{Tool: "t", SourceID: "bare", At: time.Now()})
	if err != nil || filed.Happening == "" {
		t.Errorf("a happening touching nothing gave %+v %v", filed, err)
	}
	if got := braintest.Settings().StuckAfter("invoice"); got != 72*time.Hour {
		t.Errorf("the invoice stuck age is %v", got)
	}
	if len(brain.Groups()) != 8 {
		t.Error("the groups are not eight")
	}
}
