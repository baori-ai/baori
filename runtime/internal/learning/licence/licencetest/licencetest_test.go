package licencetest_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning/licence"
	"github.com/baori-ai/baori/runtime/internal/learning/licence/licencetest"
)

// recorder is a test that records a failure instead of stopping.
type recorder struct {
	testing.TB
	failed bool
}

func (r *recorder) Helper()      {}
func (r *recorder) Fatal(...any) { r.failed = true }

// TestTheKitSignsALicenceItsKeysTrust holds a licence signed by the kit and finds it running under the kit's keys.
func TestTheKitSignsALicenceItsKeysTrust(t *testing.T) {
	kit := licencetest.New(t, licence.Momo)
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	dir := kit.Hold(t, t.TempDir(), kit.Licence(now, licence.AccountOpen))
	if _, err := os.Stat(filepath.Join(dir, "momo.json")); err != nil {
		t.Fatal(err)
	}
	checker, ok := licence.For(licence.Momo, kit.Env(t, dir), false)
	if got := checker.Check(t.Context(), now); !ok || !got.Run {
		t.Fatalf("the kit's licence gave %+v", got)
	}
}

// TestCheckFailsOnAnError fails the test on an error and not on none.
func TestCheckFailsOnAnError(t *testing.T) {
	r := &recorder{TB: t}
	licencetest.Check(r, nil)
	if r.failed {
		t.Fatal("no error failed the test")
	}
	licencetest.Check(r, errors.New("broken"))
	if !r.failed {
		t.Fatal("an error did not fail the test")
	}
}

// TestKeysFailsAKitWithNoKeys fails the test when the kit holds no key generation, and gives no key file.
func TestKeysFailsAKitWithNoKeys(t *testing.T) {
	r := &recorder{TB: t}
	if file := (licencetest.Kit{Agent: licence.Momo}).Keys(r); !r.failed || len(file.Keys) != 0 {
		t.Fatalf("a kit with no keys gave %+v, failed %v", file, r.failed)
	}
}
