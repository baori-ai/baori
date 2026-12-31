package driver_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// A run in any state that is not an end keeps the whole environment, as its version goes with the function.
//
// @obligation AC-95
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC95ARunInAnyWaitingOrActiveStateRefusesTheRemovalAndNothingIsDeleted(t *testing.T) {
	r := newStopRig(t, -1)
	d := asked(t, r, r.harness)
	for i, status := range store.Unfinished() {
		id := "run_" + status
		if err := r.kept.CreateRun(store.Run{ID: id, Status: status, Created: noon()}); err != nil {
			t.Fatal(err)
		}
		_, err := d.Remove(context.Background(), r.ref)
		var waiting *drivers.RunsWaitingError
		if !errors.As(err, &waiting) || waiting.Runs != 1 || waiting.Oldest != "2026-11-21T12:00:00Z" {
			t.Fatalf("AC-95 a %s run gave %v", status, err)
		}
		if _, gone := r.harness.recorder.count(goneGroup); gone != 0 || len(r.fake.functions) != 1 || len(r.fake.apis) != 2 {
			t.Fatalf("AC-95 a removal refused for a %s run took something away", status)
		}
		run, _, err := r.kept.LoadRun(id)
		run.Status = []string{store.RunCompleted, store.RunStopped}[i%2]
		if err = errors.Join(err, r.kept.UpdateRun(run)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.Remove(context.Background(), r.ref); err != nil {
		t.Fatalf("AC-95 with every run ended the removal gave %v", err)
	}
}

// @obligation AC-95
func TestAC95ARemovalTakesTheFunctionSchedulesAndDoorsAndNamesEveryPartItKeeps(t *testing.T) {
	fake, h, ref := deployed(t)
	want := []drivers.Part{
		{Kind: "bucket", Name: ref.ID + "-" + account},
		{Kind: "dead-letter-queue", Name: ref.ID + "-dead"},
		{Kind: "encryption-key", Name: "baori/" + ref.ID + "/BAORI_MEMORY_KEY"},
		{Kind: "front-desk", Name: ref.ID + "-desk"},
		{Kind: "images", Name: ref.ID},
		{Kind: "log-group", Name: "/aws/lambda/" + ref.ID},
		{Kind: "queue", Name: ref.ID + "-queue"},
		{Kind: "run-database", Name: clusterOf(ref)},
		{Kind: "secrets-path", Name: "baori/" + ref.ID},
	}
	for i, time := range []string{"first", "second"} {
		_, err := h.driver.Remove(context.Background(), ref)
		kept, unread := h.driver.KeptParts(context.Background(), ref)
		if err = errors.Join(err, unread); err != nil {
			t.Fatalf("AC-95 the %s removal gave %v", time, err)
		}
		slices.SortFunc(kept, func(a, b drivers.Part) int { return strings.Compare(a.Kind, b.Kind) })
		if !slices.Equal(kept, want) {
			t.Errorf("AC-95 the %s removal keeps %v, want %v", time, kept, want)
		}
		if _, gone := h.recorder.count(goneGroup); gone != i+1 || len(left(fake)) != 0 {
			t.Errorf("AC-95 the %s removal left %v and dropped %d groups", time, left(fake), gone)
		}
	}
	if deleted, n := h.recorder.count(sent.deletion); n != 0 {
		t.Errorf("AC-95 the removal deleted data: %v", deleted)
	}
}

// A run that starts while the doors are taken away keeps the function it needs, and the removal says so. Once it ended,
// the same removal takes the rest.
//
// @obligation AC-95
func TestAC95ARunThatStartsDuringARemovalKeepsItsFunction(t *testing.T) {
	fake, h, ref := deployed(t)
	h.starts = len(h.askedPins) + 2
	_, err := h.driver.Remove(t.Context(), ref)
	if !errors.Is(err, drivers.ErrPinned) || fake.functions[ref.ID] == nil {
		t.Fatalf("AC-95 a run started during the removal, which gave %v and left the function %v", err,
			fake.functions[ref.ID] != nil)
	}
	h.pinned[drivertest.Digest(1)] = false
	if _, err := h.driver.Remove(t.Context(), ref); err != nil || len(left(fake)) != 0 {
		t.Fatalf("AC-95 the removal asked again gave %v and left %v", err, left(fake))
	}
}

// goneGroup says whether the call deleted the schedules of an environment.
func goneGroup(s sent) bool {
	return s.method == http.MethodDelete && strings.HasPrefix(s.path, "/schedule-groups/")
}

// baori deploy finds what it removes, so it never makes an environment to take it away.
//
// @obligation AC-97
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC97AnEnvironmentIsFoundWithoutAnAttachAndItsConnectorGoesUnasked(t *testing.T) {
	r := newStopRig(t, -1)
	d, ctx := asked(t, r, r.harness), context.Background()
	at := drivers.Location{Account: account, Region: region}
	named := func(name string) drivers.Environment { return drivers.Environment{Name: name, Company: company} }
	_, before := r.harness.recorder.count(sent.change)
	got, there, err := d.FindEnvironment(ctx, at, named(envName))
	if err != nil || !there || got != r.ref {
		t.Fatalf("AC-97 the environment was found as %+v %v %v, want %+v", got, there, err, r.ref)
	}
	if _, there, err := d.FindEnvironment(ctx, at, named("nowhere")); err != nil || there {
		t.Fatalf("AC-97 an environment that is not there was found: %v %v", there, err)
	}
	if _, after := r.harness.recorder.count(sent.change); after != before || len(r.fake.functions) != 1 {
		t.Fatal("AC-97 finding an environment changed something")
	}
	waitingOn(t, r, "run_1", drivertest.Digest(1))
	if _, err := d.RemoveConnector(ctx, r.ref); err != nil || len(left(r.fake)) != 0 {
		t.Fatalf("AC-97 the connector's removal gave %v and left %v", err, left(r.fake))
	}
	_, err = d.RemoveConnector(ctx, drivers.EnvironmentRef{})
	if _, unnamed := d.KeptParts(ctx, drivers.EnvironmentRef{}); err == nil || unnamed == nil {
		t.Fatal("AC-97 a connector with no name was removed")
	}
}
