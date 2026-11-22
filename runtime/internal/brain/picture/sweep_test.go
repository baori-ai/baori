package picture_test

import (
	"context"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/brain/picture"
)

// @obligation AC-97
// TestHappeningsFollowTheRunRetention files happenings older and newer than the run retention age, runs the daily
// sweep, and finds the old happenings and their touches gone and every thing still there.
func TestHappeningsFollowTheRunRetention(t *testing.T) {
	ctx, w := context.Background(), newWorld(t)
	retention := picture.Retention{Picture: w.picture, Age: 30 * 24 * time.Hour}
	filed(t, w, signup(stripe, "old_1", noon().Add(-40*24*time.Hour), key(stripe, "customer", "cus_1")))
	filed(t, w, signup(stripe, "old_2", noon().Add(-31*24*time.Hour), key(stripe, "customer", "cus_2")))
	filed(t, w, signup(stripe, "new_1", noon().Add(-time.Hour), key(stripe, "customer", "cus_3")))
	swept, err := retention.Sweep(ctx, tenant, noon())
	must(t, err)
	happenings := rows(t, w, `SELECT source_id FROM brain_happenings`)
	touches := rows(t, w, `SELECT COUNT(*) FROM brain_touches`)
	things, _, _ := w.picture.Things(ctx, tenant, brain.Query{})
	if swept != 2 || len(happenings) != 1 || happenings[0] != "new_1" || touches[0] != "1" || len(things) != 3 {
		t.Fatalf("swept %d, kept %v, %s touches, %d things", swept, happenings, touches[0], len(things))
	}
}
