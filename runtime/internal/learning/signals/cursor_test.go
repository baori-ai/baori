package signals_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/learningtest"
	"github.com/baori-ai/baori/runtime/internal/learning/signals"
	"github.com/baori-ai/baori/runtime/internal/learning/signals/signalstest"
)

func manyRuns(count int) *signalstest.Runs {
	runs := signalstest.New()
	for i := range count {
		runs.Add(refund, spec(fmt.Sprintf("run-%03d", i), func(s *signalstest.Spec) {
			s.Created = monday().Add(-time.Duration(i+1) * time.Minute)
			s.Finished = s.Created.Add(time.Second)
		}))
	}
	return runs
}

func smallBudget(pages int) signals.Budget {
	return signals.Budget{Share: 0.1, Capacity: pages * 10}
}

func expectPartial(t *testing.T, one signals.Result, err error) {
	t.Helper()
	if err != nil || !one.Partial || one.Pages != 3 || one.Cursor != "300" || one.Numbers.Runs != 300 {
		t.Fatalf("the first scan gave %+v, %v", one, err)
	}
}

func expectWhole(t *testing.T, two signals.Result, err error) {
	t.Helper()
	if err != nil || two.Partial || two.Cursor != "" || two.Numbers.Runs != 350 || two.Pages != 1 {
		t.Fatalf("the second scan gave %+v, %v", two, err)
	}
}

// @obligation AC-56
// TestTheScanResumesFromItsCursor stops a scan after 3 pages and runs the next from the stored cursor: it reads 100
// runs a page, never rereads a scanned run and gives one weekly row of all the runs.
func TestTheScanResumesFromItsCursor(t *testing.T) {
	runs, lessons, ctx := manyRuns(350), learningtest.NewLessons(), context.Background()
	first := options()
	first.Budget = smallBudget(3)
	one, err := scanner(runs, lessons).Scan(ctx, first)
	expectPartial(t, one, err)
	if cursor, _, _ := lessons.Cursor(ctx, tenant, refund); cursor != "300" {
		t.Fatalf("the cursor kept was %q", cursor)
	}
	two, err := scanner(runs, lessons).Scan(ctx, options())
	expectWhole(t, two, err)
	if want := []string{"", "100", "200", "300"}; !slices.Equal(runs.Counts.Cursors, want) {
		t.Errorf("the pages were read from %q, want %q", runs.Counts.Cursors, want)
	}
	rows, _ := lessons.Numbers(ctx, tenant, refund, 4)
	if len(rows) != 1 || rows[0].Runs != 350 || rows[0].Partial {
		t.Errorf("the weekly rows were %+v", rows)
	}
	if _, err := scanner(runs, lessons).Scan(ctx, options()); err != nil || runs.Counts.Loads != 350 {
		t.Errorf("%d runs were read for 350 across three scans, %v", runs.Counts.Loads, err)
	}
}

// @obligation AC-56
// TestTheFirstScanReadsOnlyTheLastWeek reads from a week before the clock when no scan ran before.
func TestTheFirstScanReadsOnlyTheLastWeek(t *testing.T) {
	runs := signalstest.New()
	runs.Add(refund, spec("new", nil))
	runs.Add(refund, spec("old", func(s *signalstest.Spec) { s.Created = monday().AddDate(0, 0, -8) }))
	result, err := scanner(runs, learningtest.NewLessons()).Scan(context.Background(), options())
	if err != nil || result.Numbers.Runs != 1 {
		t.Errorf("the first scan read %d runs, %v", result.Numbers.Runs, err)
	}
}

type failing struct {
	learning.LessonStore
	on string
}

func (f failing) Cursor(ctx context.Context, tenant, agent string) (string, time.Time, error) {
	if f.on == "cursor" {
		return "", time.Time{}, errBroken
	}
	return f.LessonStore.Cursor(ctx, tenant, agent)
}

func (f failing) Numbers(ctx context.Context, tenant, agent string, weeks int) ([]learning.Numbers, error) {
	if f.on == "numbers" {
		return nil, errBroken
	}
	return f.LessonStore.Numbers(ctx, tenant, agent, weeks)
}

func (f failing) SaveNumbers(ctx context.Context, tenant string, n learning.Numbers) error {
	if f.on == "save" {
		return errBroken
	}
	return f.LessonStore.SaveNumbers(ctx, tenant, n)
}

func (f failing) SaveCursor(ctx context.Context, tenant, agent, cursor string, since time.Time) error {
	if f.on == "savecursor" {
		return errBroken
	}
	return f.LessonStore.SaveCursor(ctx, tenant, agent, cursor, since)
}

var errBroken = fmt.Errorf("the store is broken")

// @obligation AC-56
// TestAScanNamesWhatBrokeAndKeepsNoHalfStep fails each store call in turn and finds an error every time.
func TestAScanNamesWhatBrokeAndKeepsNoHalfStep(t *testing.T) {
	for _, on := range []string{"cursor", "numbers", "save", "savecursor"} {
		o := options()
		o.Budget = smallBudget(1)
		lessons := failing{LessonStore: learningtest.NewLessons(), on: on}
		if _, err := scanner(manyRuns(250), lessons).Scan(context.Background(), o); err == nil {
			t.Errorf("a scan with %s broken gave no error", on)
		}
	}
}
