package apply

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

// @obligation UE-16
// TestUE16TheKeptReleasesAreTheApprovedOnesNewestFirst proves Last lists the uploads that went live and are kept, for
// the environment asked, newest sequence first, at most five and at most n, marking the one serving; on disk with a
// Dir and in memory without one.
//
//nolint:gocyclo // one scenario, read top to bottom
func TestUE16TheKeptReleasesAreTheApprovedOnesNewestFirst(t *testing.T) {
	for _, onDisk := range []bool{true, false} {
		f := newFixture(t)
		if onDisk {
			f.pipeline.Dir = t.TempDir()
		}
		for seq := int64(1); seq <= 7; seq++ {
			f.run(f.upload(seq, egret.RootRef{Serial: 1}))
		}
		got, err := f.pipeline.Last(context.Background(), env, 10)
		if err != nil || len(got) != 5 || got[0].Sequence != 7 || got[4].Sequence != 3 || !got[0].Serving ||
			got[1].Serving || got[0].Digest != releaseDigest(7) {
			t.Fatalf("on disk %v: got %+v %v", onDisk, got, err)
		}
		if two, _ := f.pipeline.Last(context.Background(), env, 2); len(two) != 2 {
			t.Fatalf("on disk %v: n=2 gave %d", onDisk, len(two))
		}
		if none, _ := f.pipeline.Last(context.Background(), "other", 5); len(none) != 0 {
			t.Fatalf("on disk %v: another environment gave %+v", onDisk, none)
		}
	}
}
