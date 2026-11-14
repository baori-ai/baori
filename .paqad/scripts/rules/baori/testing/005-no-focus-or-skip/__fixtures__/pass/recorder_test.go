package suite_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/suite"
)

func TestRecorderKeepsSkips(t *testing.T) {
	suite.Record(t, func(r suite.T) {
		r.Run("skip", func(r suite.T) { r.Skip("not here") })
		r.Run("skipf", func(r suite.T) { r.Skipf("not %s", "here") })
		r.Run("skip now", func(r suite.T) { r.SkipNow() })
	})
}
