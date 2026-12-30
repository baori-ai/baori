package storewire_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/storewire"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

// @obligation AC-100
// TestAC100ARunRecordsWhatItStartedOn records the release, the version and the schema of a guard whose settings name a
// release, and nothing of any other guard.
func TestAC100ARunRecordsWhatItStartedOn(t *testing.T) {
	digest := "sha256:" + strings.Repeat("ab", 32)
	for named, want := range map[string]store.Origin{
		digest: {ReleaseDigest: digest, FunctionVersion: "12", SchemaVersion: 14}, "": {}, "latest": {},
	} {
		settings := map[string]string{"BAORI_RELEASE_DIGEST": named, "AWS_LAMBDA_FUNCTION_VERSION": "12"}
		origin := storewire.OriginOf(func(key string) string { return settings[key] }, 14)
		held := memory.New()
		if err := storewire.Originated(held, origin).CreateRun(store.Run{ID: "r"}); err != nil {
			t.Fatal(err)
		}
		if run, _, err := held.LoadRun("r"); err != nil || run.Origin != want {
			t.Errorf("AC-100 a guard of release %q recorded %+v, %v, want %+v", named, run.Origin, err, want)
		}
	}
}
