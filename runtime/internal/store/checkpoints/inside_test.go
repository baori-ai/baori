package checkpoints_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
	"github.com/baori-ai/baori/runtime/internal/store/conformance/loops"
)

func TestAC1AC2AC33TheBookInThisProcessKeepsALoopsProgress(t *testing.T) {
	loops.Run(t, loops.Harness{Fresh: func(*testing.T) checkpoints.Book { return checkpoints.NewInside() }})
}
