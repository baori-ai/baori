package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/deploy/agentimage"
	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	awsdriver "github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// keeperFake is a cloud driver at deploy's seam that still holds some digests: RollbackTo points back at a held one,
// and Deploy checks the image with the key the target was built with, as the drivers do.
type keeperFake struct {
	awsFake
	held    map[string]bool
	pointed []string
	key     cryptojob.PublicKey
	built   int
	fail    error
}

func (k *keeperFake) RollbackTo(_ context.Context, _ drivers.EnvironmentRef, digest string,
) (drivers.Release, error) {
	if k.fail != nil {
		return drivers.Release{}, k.fail
	}
	if !k.held[digest] {
		return drivers.Release{}, awsdriver.ErrNotHeld
	}
	k.pointed = append(k.pointed, digest)
	return drivers.Release{Digest: digest, Kept: []string{}}, nil
}

func (k *keeperFake) Deploy(ctx context.Context, e drivers.EnvironmentRef, image drivers.ImageRef,
) (drivers.Release, error) {
	if err := imagesig.CheckImage(k.key, image.Repository, image.Digest, image.Payload, image.Signature); err != nil {
		return drivers.Release{}, err
	}
	return k.awsFake.Deploy(ctx, e, image)
}

// keptOne is one release of a test record: agent image n, built FROM runtime r, signed by the signer.
type keptOne struct {
	n, runtime int
	signer     *drivertest.Signer
	migration  *agentimage.Migration
	bound      map[string]string
}

func keptBench(t *testing.T) (*bench, *keeperFake, *drivertest.Signer) {
	t.Helper()
	b := newBench(t)
	fake := &keeperFake{held: map[string]bool{}}
	b.deps.Targets[awsdriver.Target] = func(o Options) (drivers.Driver, error) {
		fake.key, fake.built = o.Key, fake.built+1
		return fake, nil
	}
	b.env[awsdriver.KeyBaseImage] = customerRepo
	customer := drivertest.NewSigner(t)
	b.file(t, "customer.pub", customer.PublicPEM(t))
	return b, fake, customer
}

func (b *bench) kept(t *testing.T, repo string, one keptOne) agentimage.Kept {
	t.Helper()
	var payload ImagePayload
	payload.Critical.Identity.Reference = repo
	payload.Critical.Image.Digest = drivertest.Digest(one.n)
	payload.Critical.Type = imagesig.SimpleSigningType
	payload.Optional = map[string]string{RuntimeDigestKey: drivertest.Digest(one.runtime)}
	for key, value := range one.bound {
		payload.Optional[key] = value
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	pin := b.trusted.Image(t, runtimeRepo, drivertest.Digest(one.runtime))
	return agentimage.Kept{
		Image: repo + "@" + drivertest.Digest(one.n), Digest: drivertest.Digest(one.n),
		RuntimeDigest: drivertest.Digest(one.runtime), Payload: body, Signature: string(one.signer.Sign(t, body)),
		PinBundle: agentimage.PinImage{Image: refOf(pin), Payload: pin.Payload, Signature: pin.Signature},
		Migration: one.migration,
	}
}

// record writes .baori/releases/<target>-production.json under the bench folder, newest release first, with the
// record's own publicKey set to the attacker's key so a test proves it is never read.
func (b *bench) record(t *testing.T, rollbackTo int, releases ...keptOne) {
	t.Helper()
	b.recordFor(t, recordAt{target: awsdriver.Target, repo: customerRepo}, rollbackTo, releases...)
}

// recordAt is the target a test record is for and the customer repository its images are in.
type recordAt struct{ target, repo string }

func (b *bench) recordFor(t *testing.T, at recordAt, rollbackTo int, releases ...keptOne) {
	t.Helper()
	kept := []map[string]any{}
	for _, one := range releases {
		raw, _ := json.Marshal(b.kept(t, at.repo, one))
		var entry map[string]any
		_ = json.Unmarshal(raw, &entry)
		entry["publicKey"] = string(b.other.PublicPEM(t))
		kept = append(kept, entry)
	}
	to := drivertest.Digest(rollbackTo)
	data, _ := json.Marshal(map[string]any{
		"version": 1, "target": at.target, "environment": envProduction, "live": drivertest.Digest(releases[0].n),
		"rollbackTo": to, "releases": kept,
	})
	dir := filepath.Join(b.dir, agentimage.ReleasesDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, at.target+"-production.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func (b *bench) rollbackArgs(more ...string) []string {
	return append(append(awsArgs(), "--rollback-kept", "--root", b.dir, "--image-key",
		filepath.Join(b.dir, "customer.pub")), more...)
}

// @obligation SV-98
// @obligation AC-62
// TestAC62RollbackPointsBackAtTheKeptDigestWithNoBuildPushOrSignAndARerunEndsThere proves a rollback reads the
// record, points the environment back at the kept digest the record names, installs nothing new, and a rerun ends on
// the same image.
func TestAC62RollbackPointsBackAtTheKeptDigestWithNoBuildPushOrSignAndARerunEndsThere(t *testing.T) {
	b, fake, customer := keptBench(t)
	fake.held[drivertest.Digest(2)], fake.held[drivertest.Digest(3)] = true, true
	b.record(t, 2, keptOne{n: 3, runtime: 1, signer: customer}, keptOne{n: 2, runtime: 1, signer: customer})
	for range 2 {
		result, code, _ := b.run(t, b.rollbackArgs())
		if code != 0 || result.Step != StepRollback || result.Digest != drivertest.Digest(2) {
			t.Fatalf("AC-62 got %d %+v", code, result)
		}
	}
	if !slices.Equal(fake.pointed, []string{drivertest.Digest(2), drivertest.Digest(2)}) || len(fake.installs) != 0 {
		t.Fatalf("AC-62 pointed %v, installed %v", fake.pointed, fake.installs)
	}
	if fake.key.ID != customer.Public().ID {
		t.Fatal("AC-62 the driver was not built with the customer key from --image-key")
	}
}

// @obligation AC-62
// TestAC62AKeptImageFromBeforeARuntimeUpgradeIsDeployedByDigestWhenTheDriverNoLongerHoldsIt proves a release built
// FROM an older pinned runtime passes with the pin bundle it ran with, and goes out through Deploy by digest with its
// kept signed payload when the cloud no longer holds it.
func TestAC62AKeptImageFromBeforeARuntimeUpgradeIsDeployedByDigestWhenTheDriverNoLongerHoldsIt(t *testing.T) {
	b, fake, customer := keptBench(t)
	b.record(t, 4, keptOne{n: 5, runtime: 1, signer: customer}, keptOne{n: 4, runtime: 8, signer: customer})
	result, code, _ := b.run(t, b.rollbackArgs())
	want := []string{"deploy production " + customerRepo + "@" + drivertest.Digest(4)}
	if code != 0 || result.Digest != drivertest.Digest(4) || !slices.Equal(fake.installs, want) {
		t.Fatalf("AC-62 got %d %+v, installs %v", code, result, fake.installs)
	}
}

// fullFake is a driver whose Deploy is held back by the releases that hold waiting runs.
type fullFake struct{ *keeperFake }

func (fullFake) Deploy(context.Context, drivers.EnvironmentRef, drivers.ImageRef) (drivers.Release, error) {
	return drivers.Release{}, &drivers.PinLimitError{Releases: 6, Allowed: 5, Runs: 6}
}

func (f fullFake) Restore(ctx context.Context, e drivers.EnvironmentRef, image drivers.ImageRef,
) (drivers.Release, error) {
	return f.keeperFake.Deploy(ctx, e, image)
}

// @obligation AC-103
// TestAC103ARollbackIsNotHeldBackByTheReleasesWithWaitingRuns proves that a kept image AWS no longer holds a version
// of goes out again however many older releases hold runs that are not finished.
func TestAC103ARollbackIsNotHeldBackByTheReleasesWithWaitingRuns(t *testing.T) {
	b, fake, customer := keptBench(t)
	b.deps.Targets[awsdriver.Target] = func(o Options) (drivers.Driver, error) {
		fake.key = o.Key
		return fullFake{fake}, nil
	}
	b.record(t, 4, keptOne{n: 5, runtime: 1, signer: customer}, keptOne{n: 4, runtime: 1, signer: customer})
	result, code, _ := b.run(t, b.rollbackArgs())
	if code != 0 || result.Digest != drivertest.Digest(4) || len(fake.installs) != 1 {
		t.Fatalf("AC-103 got %d %+v, installs %v", code, result, fake.installs)
	}
}

// @obligation AC-62
// TestAC62ANamedKeptDigestIsTheOneRolledBackTo proves --rollback-digest picks a kept release other than the default.
func TestAC62ANamedKeptDigestIsTheOneRolledBackTo(t *testing.T) {
	b, fake, customer := keptBench(t)
	fake.held[drivertest.Digest(1)] = true
	b.record(t, 2, keptOne{n: 3, runtime: 1, signer: customer}, keptOne{n: 2, runtime: 1, signer: customer},
		keptOne{n: 1, runtime: 1, signer: customer})
	result, code, _ := b.run(t, b.rollbackArgs("--rollback-digest", drivertest.Digest(1)))
	if code != 0 || result.Digest != drivertest.Digest(1) || !slices.Equal(fake.pointed, []string{drivertest.Digest(1)}) {
		t.Fatalf("AC-62 got %d %+v, pointed %v", code, result, fake.pointed)
	}
}

// @obligation AC-62
// TestAC62ARecordSignedWithItsOwnKeyIsRefusedBeforeAnyCloudCall proves the record's publicKey is never trusted: a
// record signed by the key it carries fails under the customer's own --image-key, and no driver is built.
func TestAC62ARecordSignedWithItsOwnKeyIsRefusedBeforeAnyCloudCall(t *testing.T) {
	b, fake, _ := keptBench(t)
	b.record(t, 2, keptOne{n: 3, runtime: 1, signer: b.other}, keptOne{n: 2, runtime: 1, signer: b.other})
	result, code, _ := b.run(t, b.rollbackArgs())
	if code != exitRefused || result.Code != CodeRecordUntrusted || result.Step != StepRollback || fake.built != 0 {
		t.Fatalf("AC-62 got %d %+v, drivers built %d", code, result, fake.built)
	}
}

// @obligation AC-62
// TestAC62NoRecordOrAnUnreadableKeyIsRefusedBeforeAnyCloudCall proves a missing record says nothing is kept and an
// unreadable --image-key is named, both before any driver is built.
func TestAC62NoRecordOrAnUnreadableKeyIsRefusedBeforeAnyCloudCall(t *testing.T) {
	b, fake, _ := keptBench(t)
	if result, _, _ := b.run(t, b.rollbackArgs()); result.Code != CodeNothingKept {
		t.Fatalf("AC-62 no record gave %+v", result)
	}
	args := append(awsArgs(), "--rollback-kept", "--root", b.dir, "--image-key", filepath.Join(b.dir, "broken.pub"))
	if result, _, _ := b.run(t, args); result.Code != CodeKeyUnreadable {
		t.Fatalf("AC-62 a broken key gave %+v", result)
	}
	if fake.built != 0 {
		t.Fatalf("AC-62 a refused rollback built %d drivers", fake.built)
	}
}

// @obligation AC-62
// TestAC62ABreakingMarkerTheSignedPayloadBindsCannotBeDeletedFromTheRecord proves a newer release whose signed payload
// binds a non-additive migration refuses the rollback, honestly recorded or with the record's flag deleted.
func TestAC62ABreakingMarkerTheSignedPayloadBindsCannotBeDeletedFromTheRecord(t *testing.T) {
	b, fake, customer := keptBench(t)
	bound := map[string]string{MigrationBreakingKey: "true", MigrationLevelKey: "4"}
	b.record(t, 2, keptOne{n: 3, runtime: 1, signer: customer, bound: bound}, keptOne{n: 2, runtime: 1, signer: customer})
	if result, _, _ := b.run(t, b.rollbackArgs()); result.Code != CodeRecordUntrusted {
		t.Fatalf("AC-62 a deleted breaking flag gave %+v", result)
	}
	honest := &agentimage.Migration{Level: 4, Breaking: true}
	b.record(t, 2, keptOne{n: 3, runtime: 1, signer: customer, bound: bound, migration: honest},
		keptOne{n: 2, runtime: 1, signer: customer})
	if result, _, _ := b.run(t, b.rollbackArgs()); result.Code != CodeNotAdditive {
		t.Fatalf("AC-62 an honest breaking flag gave %+v", result)
	}
	changed := &agentimage.Migration{Level: 3, Breaking: true}
	b.record(t, 2, keptOne{n: 3, runtime: 1, signer: customer, bound: bound, migration: changed},
		keptOne{n: 2, runtime: 1, signer: customer})
	if result, _, _ := b.run(t, b.rollbackArgs()); result.Code != CodeRecordUntrusted || fake.built != 0 {
		t.Fatalf("AC-62 a changed level gave %+v", result)
	}
}

// @obligation AC-62
// TestAC62RollbackFlagsThatDoNotGoTogetherAreRefused proves --rollback-kept needs the customer's key alone, goes on a
// cloud target only, and --rollback-digest needs it.
func TestAC62RollbackFlagsThatDoNotGoTogetherAreRefused(t *testing.T) {
	b, _, _ := keptBench(t)
	digest := drivertest.Digest(1)
	cases := map[string][]string{
		"no key":        append(awsArgs(), "--rollback-kept"),
		"with an image": b.rollbackArgs("--image", customerRepo+"@"+digest),
		"with payload":  b.rollbackArgs("--image-payload", "p"),
		"bad digest":    b.rollbackArgs("--rollback-digest", "sha256:short"),
		"digest alone":  append(awsArgs(), "--rollback-digest", digest),
		"on a server":   b.args("--rollback-kept", "--image-key", filepath.Join(b.dir, "customer.pub")),
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			if result, code, _ := b.run(t, args); code != exitRefused || result.Code != CodeBadFlag {
				t.Fatalf("AC-62 got %d %+v", code, result)
			}
		})
	}
}
