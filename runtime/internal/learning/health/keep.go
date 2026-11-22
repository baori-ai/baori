package health

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// Shelf keeps each week's report as the document it was made, by tenant and week, and gives the newest back.
type Shelf interface {
	Save(ctx context.Context, tenant, week string, document []byte) error
	Latest(ctx context.Context, tenant string) ([]byte, bool, error)
}

// Keeper makes the weekly report and keeps it on a shelf, so the console shows what Momo's Monday run made.
type Keeper struct {
	Maker Maker
	Shelf Shelf
}

// Make makes the report of the week that ended before now and keeps it, replacing the one of the same week.
func (k Keeper) Make(ctx context.Context, tenant string, now time.Time) (Weekly, error) {
	weekly, err := k.Maker.Make(ctx, tenant, now)
	if err != nil {
		return Weekly{}, err
	}
	document, err := json.Marshal(weekly)
	if err != nil {
		return Weekly{}, fmt.Errorf("writing the weekly report: %w", err)
	}
	if err := k.Shelf.Save(ctx, tenant, weekly.Report.Week, document); err != nil {
		return Weekly{}, fmt.Errorf("keeping the weekly report of %s: %w", weekly.Report.Week, err)
	}
	return weekly, nil
}

// Latest gives the newest report kept, and false when none was made yet.
func (k Keeper) Latest(ctx context.Context, tenant string) (Weekly, bool, error) {
	document, found, err := k.Shelf.Latest(ctx, tenant)
	if err != nil || !found {
		return Weekly{}, false, err
	}
	var weekly Weekly
	if err := json.Unmarshal(document, &weekly); err != nil {
		return Weekly{}, false, fmt.Errorf("reading the weekly report kept: %w", err)
	}
	return weekly, true, nil
}
