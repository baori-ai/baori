package suite_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/suite"
)

func TestSkipsAfterARecorder(t *testing.T) {
	suite.Record(t, func(t suite.T) { t.Run("one", func(t suite.T) {}) })
	t.Skip("the real test is skipped")
}

func TestSkipsInsideARecorder(t *testing.T) {
	suite.Record(t, func(r suite.T) {
		t.SkipNow()
	})
}
