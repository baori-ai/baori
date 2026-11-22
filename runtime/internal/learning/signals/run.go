package signals

import (
	"context"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

func (s *Scanner) begin(ctx context.Context, o Options, now time.Time) (*scan, string, time.Time, error) {
	cursor, since, err := s.Store.Cursor(ctx, o.Tenant, o.Agent)
	if err != nil {
		return nil, "", time.Time{}, fmt.Errorf("reading the scan cursor of %s: %w", o.Agent, err)
	}
	if since.IsZero() {
		since = now.AddDate(0, 0, -FirstScanDays)
	}
	week := Week(now)
	c := &scan{
		s: s, o: o, numbers: learning.Numbers{Agent: o.Agent, Week: week}, issues: newGrouping(),
		people: map[string]map[string]bool{}, outputs: map[string]*outputs{},
	}
	held, err := s.Store.Numbers(ctx, o.Tenant, o.Agent, 1)
	if err != nil {
		return nil, "", time.Time{}, fmt.Errorf("reading the weekly row of %s: %w", o.Agent, err)
	}
	if len(held) == 1 && held[0].Week == week {
		c.numbers = held[0]
	}
	return c, cursor, since, nil
}

// Scan reads the agent's runs that finished since its last scan, one page at a time from the stored cursor, and keeps
// the week's row and the cursor. It stops before a page the budget share does not allow and says so in a partial row;
// the next scan resumes from the cursor. Once whole, the week is judged against the rows of earlier weeks.
func (s *Scanner) Scan(ctx context.Context, o Options) (Result, error) {
	now := s.Clock()
	c, cursor, since, err := s.begin(ctx, o, now)
	if err != nil {
		return Result{}, err
	}
	pages, partial := 0, false
	for {
		if !o.Budget.Allows(pages) {
			partial = true
			break
		}
		next, err := c.page(ctx, since, cursor)
		if err != nil {
			return Result{}, err
		}
		pages++
		cursor = next
		if cursor == "" {
			break
		}
		if err := s.checkpoint(ctx, c, cursor, since); err != nil {
			return Result{}, err
		}
	}
	return s.finish(ctx, c, partial, cursor, since, now, pages)
}

func (s *Scanner) checkpoint(ctx context.Context, c *scan, cursor string, since time.Time) error {
	c.numbers.Partial = true
	if err := s.Store.SaveNumbers(ctx, c.o.Tenant, c.numbers); err != nil {
		return fmt.Errorf("keeping the numbers of %s: %w", c.o.Agent, err)
	}
	if err := s.Store.SaveCursor(ctx, c.o.Tenant, c.o.Agent, cursor, since); err != nil {
		return fmt.Errorf("keeping the scan cursor of %s: %w", c.o.Agent, err)
	}
	return nil
}

func (s *Scanner) finish(ctx context.Context, c *scan, partial bool, cursor string, since, now time.Time,
	pages int,
) (Result, error) {
	o := c.o
	if !partial {
		since = now
		c.slowRuns(o.factor())
	}
	if err := s.Store.SaveCursor(ctx, o.Tenant, o.Agent, cursor, since); err != nil {
		return Result{}, fmt.Errorf("keeping the scan cursor of %s: %w", o.Agent, err)
	}
	delete(c.numbers.Signals, learning.SignalCostAnomaly)
	kinds, err := s.Judge(ctx, o, c.numbers)
	if err != nil {
		return Result{}, err
	}
	for _, kind := range kinds {
		c.note(learning.Signal{Agent: o.Agent, Kind: kind, At: now, Value: float64(c.numbers.CostMicros)})
	}
	result := c.result(partial, cursor, pages)
	if err := s.Store.SaveNumbers(ctx, o.Tenant, result.Numbers); err != nil {
		return Result{}, fmt.Errorf("keeping the numbers of %s: %w", o.Agent, err)
	}
	return result, nil
}
