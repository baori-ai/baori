package picture

import (
	"context"
	"log/slog"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
)

// Intake is the 15 minute tick that files what inputs queued.
type Intake struct {
	Picture brain.Picture
	Desk    frontdesk.Desk
	Now     func() time.Time
	Log     *slog.Logger
	// Emit gives an event to the run's event stream; its value holds ids, codes, counts and timestamps only.
	Emit func(ctx context.Context, tenant, name string, value map[string]any)
}

// Result is what one tick did, in counts.
type Result struct {
	Skipped   bool
	Pages     int
	Filed     int
	Duplicate int
	Failed    int
}

// Tick reads the front desk's count first and ends without opening the run database when nothing is queued. Otherwise
// it files at most brain.IntakeTake happenings, brain.IntakePage at a time, moves the count down after each page as the
// page's checkpoint, parks a happening that fails to file with its error, and logs the counts of every page.
func (i Intake) Tick(ctx context.Context, tenant string) (Result, error) {
	var result Result
	seen, err := Queued(ctx, i.Desk, tenant)
	if err != nil || seen == 0 {
		result.Skipped = err == nil
		return result, err
	}
	processed, drained := 0, false
	for processed < brain.IntakeTake && !drained && err == nil {
		var taken int
		taken, drained, err = i.page(ctx, tenant, min(brain.IntakePage, brain.IntakeTake-processed), &result)
		processed += taken
	}
	if phantom := seen - int64(processed); err == nil && drained && phantom > 0 {
		err = Count(ctx, i.Desk, tenant, -phantom, i.Now())
	}
	i.Log.InfoContext(ctx, "brain intake tick", "tenant", tenant, "pages", result.Pages, "filed", result.Filed,
		"duplicate", result.Duplicate, "failed", result.Failed)
	return result, err
}

func (i Intake) page(ctx context.Context, tenant string, limit int, result *Result) (int, bool, error) {
	page, next, err := i.Picture.Take(ctx, tenant, "", limit)
	if err != nil || len(page) == 0 {
		return 0, next == "", err
	}
	before := *result
	if err = i.file(ctx, tenant, page, result); err != nil {
		return 0, false, err
	}
	result.Pages++
	i.Log.InfoContext(ctx, "brain intake page", "tenant", tenant, "page", result.Pages,
		"filed", result.Filed-before.Filed, "duplicate", result.Duplicate-before.Duplicate,
		"failed", result.Failed-before.Failed)
	return len(page), next == "", Count(ctx, i.Desk, tenant, -int64(len(page)), i.Now())
}

func (i Intake) file(ctx context.Context, tenant string, page []brain.Happening, result *Result) error {
	for _, h := range page {
		filed, err := i.Picture.File(ctx, tenant, h)
		switch {
		case err != nil:
			result.Failed++
			if err = i.Picture.Park(ctx, tenant, h, err); err != nil {
				return err
			}
		case filed.Duplicate:
			result.Duplicate++
		default:
			result.Filed++
			i.said(ctx, tenant, filed)
		}
	}
	return nil
}

func (i Intake) said(ctx context.Context, tenant string, filed brain.Filed) {
	if i.Emit == nil {
		return
	}
	i.Emit(ctx, tenant, events.NamePictureFiled, map[string]any{
		"happening": filed.Happening, "things": len(filed.Things), "created": filed.Created, "linked": filed.Linked,
	})
}
