package keystoretest_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore/keystoretest"
)

func TestRun(t *testing.T) {
	keystoretest.Run(t, func(*testing.T) keystore.Backend { return keystore.Memory() })
}
