package storewire

import (
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/release"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// OriginOf is what every run this guard creates is recorded to have started on: the release digest the deploy put in
// the settings of the version, that version and the schema version of the store. A guard whose settings name no
// release records nothing.
func OriginOf(env func(string) string, schemaVersion int) store.Origin {
	digest := env(release.DigestSetting)
	if !store.IsReleaseDigest(digest) {
		return store.Origin{}
	}
	return store.Origin{
		ReleaseDigest: digest, FunctionVersion: env(release.VersionSetting), SchemaVersion: schemaVersion,
	}
}

// Originated gives the store with each run it creates carrying what it started on.
func Originated(held store.Store, origin store.Origin) store.Store {
	return originated{Store: held, origin: origin}
}

type originated struct {
	store.Store
	origin store.Origin
}

// CreateRun records the run with what it starts on.
func (o originated) CreateRun(run store.Run) error {
	run.Origin = o.origin
	return o.Store.CreateRun(run)
}
