package embedded_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/memory/conformance"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
	storeconformance "github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

// harness opens a fresh embedded store per driver, and a restart closes it and opens the same file again.
func harness(t *testing.T) conformance.Harness {
	t.Helper()
	fresh, restart := drivers(t, func(s *embedded.Store) *sqlstore.Memory { return s.Memory(embedded.Name) })
	return conformance.Harness{
		Fresh:   func() wire.Driver { return fresh() },
		Restart: func(d wire.Driver) wire.Driver { return restart(d.(*sqlstore.Memory)) },
	}
}

func TestAC10AC19MemoryConformanceDriverChecksOnTheEmbeddedStore(t *testing.T) {
	conformance.Driver(t, harness(t))
}

func TestAC10TheRetentionScanOnTheEmbeddedStore(t *testing.T) {
	h := harness(t)
	storeconformance.Retention(t, h.Fresh, h.Restart)
}
