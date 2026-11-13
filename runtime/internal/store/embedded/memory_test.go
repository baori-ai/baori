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
	held := map[*sqlstore.Memory]*embedded.Store{}
	opened := func(path string) wire.Driver {
		s := open(t, path)
		t.Cleanup(func() { _ = s.Close() })
		driver := s.Memory(embedded.Name)
		held[driver] = s
		return driver
	}
	return conformance.Harness{
		Fresh: func() wire.Driver { return opened(pathIn(t)) },
		Restart: func(d wire.Driver) wire.Driver {
			s := held[d.(*sqlstore.Memory)]
			if err := s.Close(); err != nil {
				t.Fatalf("closing: %v", err)
			}
			return opened(s.Path())
		},
	}
}

func TestAC10AC19MemoryConformanceDriverChecksOnTheEmbeddedStore(t *testing.T) {
	conformance.Driver(t, harness(t))
}

func TestAC10TheRetentionScanOnTheEmbeddedStore(t *testing.T) {
	h := harness(t)
	storeconformance.Retention(t, h.Fresh, h.Restart)
}
