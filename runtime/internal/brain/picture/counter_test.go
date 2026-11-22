package picture_test

import (
	"context"

	"github.com/baori-ai/baori/runtime/internal/brain/picture"
)

func countQueued(w *world, by int64) error {
	return picture.Count(context.Background(), w.desk, tenant, by, w.clock.Now())
}
