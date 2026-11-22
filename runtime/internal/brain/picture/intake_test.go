package picture_test

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/brain/picture"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
)

type spy struct {
	brain.Picture
	takes []int
	files int
	calls int
}

func (s *spy) Take(ctx context.Context, tenant, cursor string, limit int) ([]brain.Happening, string, error) {
	s.calls++
	s.takes = append(s.takes, limit)
	return s.Picture.Take(ctx, tenant, cursor, limit)
}

func (s *spy) File(ctx context.Context, tenant string, h brain.Happening) (brain.Filed, error) {
	s.calls++
	s.files++
	return s.Picture.File(ctx, tenant, h)
}

func queueMany(t *testing.T, w *world, n int) {
	t.Helper()
	batch := make([]brain.Happening, n)
	for at := range batch {
		batch[at] = signup(stripe, "evt_"+strconv.Itoa(at), noon(), key(stripe, "customer", "cus_"+strconv.Itoa(at)))
	}
	queued, err := w.picture.Queue(context.Background(), tenant, batch)
	must(t, err)
	must(t, countQueued(w, int64(queued)))
}

// @obligation AC-100
// TestAnEmptyTickSkips ticks with nothing counted on the front desk and finds the run database never touched.
func TestAnEmptyTickSkips(t *testing.T) {
	w := newWorld(t)
	counting := &spy{Picture: w.picture}
	intake := w.intake()
	intake.Picture = counting
	result, err := intake.Tick(context.Background(), tenant)
	if err != nil || !result.Skipped || counting.calls != 0 || w.logs.Len() != 0 {
		t.Fatalf("an empty tick gave %+v %v after %d calls", result, err, counting.calls)
	}
}

// @obligation AC-101
// TestIntakeTakesFiveThousandInPagesOfFiveHundred queues 7,500 happenings, ticks once, and finds 5,000 filed in ten
// pages of 500, the count down by a page each time, and 2,500 left for the next tick.
func TestIntakeTakesFiveThousandInPagesOfFiveHundred(t *testing.T) {
	ctx, w := context.Background(), newWorld(t)
	queueMany(t, w, 7500)
	counting := &spy{Picture: w.picture}
	intake := w.intake()
	intake.Picture = counting
	result, err := intake.Tick(ctx, tenant)
	must(t, err)
	left, _ := picture.Queued(ctx, w.desk, tenant)
	m, _ := w.picture.Measures(ctx, tenant, noon())
	if result.Filed != 5000 || result.Pages != 10 || counting.files != 5000 || left != 2500 || m.Queued != 2500 {
		t.Fatalf("filed %d in %d pages, count %d, %d still queued", result.Filed, result.Pages, left, m.Queued)
	}
	onlyPagesOf500(t, w, counting)
	next, err := w.intake().Tick(ctx, tenant)
	left, _ = picture.Queued(ctx, w.desk, tenant)
	if err != nil || next.Filed != 2500 || left != 0 {
		t.Fatalf("the next tick filed %d and left %d: %v", next.Filed, left, err)
	}
}

func onlyPagesOf500(t *testing.T, w *world, counting *spy) {
	t.Helper()
	for _, limit := range counting.takes {
		if limit != brain.IntakePage {
			t.Fatalf("a page took %d, want %d", limit, brain.IntakePage)
		}
	}
	if strings.Count(w.logs.String(), "brain intake page") != 10 {
		t.Error("a page was not logged as a checkpoint")
	}
}

// @obligation AC-102
// TestAFailedHappeningIsParkedAndTheBatchCarriesOn queues three happenings, one of an unknown kind, and finds it parked
// with its error, the other two filed, and the three counts logged.
func TestAFailedHappeningIsParkedAndTheBatchCarriesOn(t *testing.T) {
	ctx, w := context.Background(), newWorld(t)
	bad := signup(stripe, "evt_bad", noon())
	bad.Touches[0].Kind = "lead"
	batch := []brain.Happening{
		signup(stripe, "evt_1", noon(), key(stripe, "customer", "cus_1")), bad,
		signup(stripe, "evt_2", noon(), key(stripe, "customer", "cus_2")),
	}
	queued, err := w.picture.Queue(ctx, tenant, batch)
	must(t, err)
	must(t, countQueued(w, int64(queued)))
	result, err := w.intake().Tick(ctx, tenant)
	must(t, err)
	parked := rows(t, w, `SELECT error FROM brain_waiting WHERE parked = 1 AND source_id = 'evt_bad'`)
	if result.Filed != 2 || result.Failed != 1 || len(parked) != 1 || !strings.Contains(parked[0], "lead") {
		t.Fatalf("filed %d, failed %d, parked %v", result.Filed, result.Failed, parked)
	}
	if !strings.Contains(w.logs.String(), "filed=2") || !strings.Contains(w.logs.String(), "failed=1") ||
		!strings.Contains(w.logs.String(), "duplicate=0") {
		t.Errorf("the counts were not logged: %s", w.logs.String())
	}
	again, err := w.intake().Tick(ctx, tenant)
	if err != nil || again.Pages != 0 {
		t.Errorf("a parked happening was taken again: %+v %v", again, err)
	}
}

type fault struct {
	brain.Picture
	take, park error
	files      error
}

func (f fault) Take(ctx context.Context, tenant, cursor string, limit int) ([]brain.Happening, string, error) {
	if f.take != nil {
		return nil, "", f.take
	}
	return f.Picture.Take(ctx, tenant, cursor, limit)
}

func (f fault) File(ctx context.Context, tenant string, h brain.Happening) (brain.Filed, error) {
	if f.files != nil {
		return brain.Filed{}, f.files
	}
	return f.Picture.File(ctx, tenant, h)
}

func (f fault) Park(context.Context, string, brain.Happening, error) error {
	return f.park
}

type brokenDesk struct{ frontdesk.Desk }

func (brokenDesk) Get(context.Context, frontdesk.Key) (frontdesk.Item, bool, error) {
	return frontdesk.Item{}, false, frontdesk.ErrUnreachable
}

// @obligation AC-102
// TestATickFailsClosedWhenTheDeskOrTheRunDatabaseFails reads the edges: a desk that cannot be read, a take that fails,
// a filing and a parking that both fail, and a count that ran ahead of the queue.
func TestATickFailsClosedWhenTheDeskOrTheRunDatabaseFails(t *testing.T) {
	ctx, w := context.Background(), newWorld(t)
	intake := w.intake()
	intake.Desk = brokenDesk{}
	if result, err := intake.Tick(ctx, tenant); !errors.Is(err, frontdesk.ErrUnreachable) || result.Skipped {
		t.Errorf("a desk that failed gave %+v %v", result, err)
	}
	must(t, countQueued(w, 3))
	boom := errors.New("down")
	intake = w.intake()
	intake.Picture = fault{Picture: w.picture, take: boom}
	if _, err := intake.Tick(ctx, tenant); !errors.Is(err, boom) {
		t.Errorf("a failed take gave %v", err)
	}
	queueMany(t, w, 1)
	intake.Picture = fault{Picture: w.picture, files: boom, park: boom}
	if _, err := intake.Tick(ctx, tenant); !errors.Is(err, boom) {
		t.Errorf("a failed park gave %v", err)
	}
	phantom, err := w.intake().Tick(ctx, tenant)
	left, _ := picture.Queued(ctx, w.desk, tenant)
	if err != nil || phantom.Filed != 1 || left != 0 {
		t.Errorf("a count ahead of the queue left %d after %+v %v", left, phantom, err)
	}
}

// @obligation AC-102
// TestTheFilingsAreSaidAsCountsOnly gives every filed happening's event its ids and counts.
func TestTheFilingsAreSaidAsCountsOnly(t *testing.T) {
	ctx, w := context.Background(), newWorld(t)
	queueMany(t, w, 2)
	said := []map[string]any{}
	intake := w.intake()
	intake.Emit = func(_ context.Context, _, name string, value map[string]any) {
		if name != "picture.filed" {
			t.Errorf("the event is %s", name)
		}
		said = append(said, value)
	}
	if _, err := intake.Tick(ctx, tenant); err != nil {
		t.Fatal(err)
	}
	if len(said) != 2 || said[0]["created"] != 1 || said[0]["things"] != 1 {
		t.Errorf("said %v", said)
	}
	w.clock.Set(noon().Add(time.Hour))
	if left, _ := picture.Queued(ctx, w.desk, tenant); left != 0 {
		t.Errorf("%d left", left)
	}
}
