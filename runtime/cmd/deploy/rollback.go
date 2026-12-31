package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/baori-ai/baori/runtime/cmd/deploy/agentimage"
	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// StepRollback is the redeploy of a kept release, named in every refusal.
const StepRollback = "roll back to a kept release"

// The keys of the customer-signed payload's optional map that bind a release's run database migration: the level its
// runtime ran at and whether the step that brought it was not additive. A record that drops or changes what the
// signed payload binds is refused, so a deleted breaking flag is found for every release signed with these keys.
const (
	MigrationLevelKey    = "baori.migration-level"
	MigrationBreakingKey = "baori.migration-breaking"
)

// errMigrationUnbound says a release record's migration differs from what the release's signed payload binds.
var errMigrationUnbound = errors.New("a release's migration differs from what its signed payload binds")

const recoverRecord = "Give the customer's own public key file with --image-key, the one in your Baori config, " +
	"never one from the release record."

// keeper is a driver that points the environment back at a release it still holds, as the cloud drivers do.
type keeper interface {
	RollbackTo(ctx context.Context, environment drivers.EnvironmentRef, digest string) (drivers.Release, error)
}

// rollbackKept redeploys a kept release with no build, push or sign. The release record is untrusted: every release
// in it is checked again with the customer's key from --image-key, never the record's own, and Baori's release key,
// before any cloud call. The driver points the environment back at the version that holds the digest; a driver that
// no longer holds it gets the kept image, by digest, deployed again, however many older releases hold waiting runs. A
// rerun ends on the same image.
func rollbackKept(ctx context.Context, target Target, o Options) (Result, error) {
	if err := cloudOnly(o.Flags); err != nil {
		return Result{}, err
	}
	chosen, err := keptRelease(o.Flags, envOf(o), o.Key)
	if err != nil {
		return Result{}, err
	}
	o.Image, o.Key = chosen.Image, chosen.key
	driver, environment, err := reach(ctx, target, o, o.Flags.Environment, settingsOf(o.Flags), nil)
	if err != nil {
		return Result{}, err
	}
	release, err := redeploy(ctx, driver, environment, chosen.Image)
	if err != nil {
		return Result{}, refuse(StepRollback, CodeFailed, rerun, err)
	}
	return Result{OK: true, Step: StepRollback, Digest: release.Digest, Kept: release.Kept}, nil
}

func redeploy(ctx context.Context, driver drivers.Driver, environment drivers.EnvironmentRef,
	image drivers.ImageRef,
) (drivers.Release, error) {
	if back, ok := driver.(keeper); ok {
		release, err := back.RollbackTo(ctx, environment, image.Digest)
		if !errors.Is(err, drivers.ErrNotSupported) {
			return release, err
		}
	}
	return drivers.Restore(ctx, driver, environment, image)
}

// kept is a verified kept release and the customer key its image is deployed under.
type kept struct {
	agentimage.Chosen
	key cryptojob.PublicKey
}

// keptRelease reads the record and gives the release to redeploy, once every release in it verifies and the
// migration each signed payload binds agrees with the record.
func keptRelease(f Flags, env func(string) string, release cryptojob.PublicKey) (kept, error) {
	customer, err := customerKey(f.ImageKey)
	if err != nil {
		return kept{}, refuse(StepRollback, CodeKeyUnreadable, recoverRecord, err)
	}
	record, err := agentimage.ReadRecord(f.Root, f.Target, f.Environment)
	if err != nil {
		return kept{}, recordRefusal(err)
	}
	if f.RollbackDigest != "" {
		record.RollbackTo = &f.RollbackDigest
	}
	repository := ""
	if named := env(baseKeyOf(f.Target)); named != "" {
		repository, _, _ = agentimage.Repository(named)
	}
	chosen, err := agentimage.Pick(record, agentimage.Trust{Customer: customer, Release: release, Repository: repository})
	if err == nil || errors.Is(err, agentimage.ErrNotAdditive) {
		if unbound := boundMigrations(record); unbound != nil {
			err = fmt.Errorf("%w: %w", agentimage.ErrRecordUntrusted, unbound)
		}
	}
	if err != nil {
		return kept{}, recordRefusal(err)
	}
	return kept{Chosen: chosen, key: customer}, nil
}

func customerKey(path string) (cryptojob.PublicKey, error) {
	pem, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return cryptojob.PublicKey{}, agentimage.ErrUnreadableFile
	}
	return imagesig.ParseKey(pem)
}

func recordRefusal(err error) *refusal {
	switch {
	case errors.Is(err, agentimage.ErrNothingKept):
		return refuse(StepRollback, CodeNothingKept, "Run baori deploy: it builds, signs and records a release.", err)
	case errors.Is(err, agentimage.ErrNotAdditive):
		return refuse(StepRollback, CodeNotAdditive, "Redeploy the earlier commit with baori deploy.", err)
	}
	return refuse(StepRollback, CodeRecordUntrusted, recoverRecord, err)
}

// boundMigrations refuses a record whose migration for a release differs from what that release's signed payload
// binds. It runs once Pick has verified every payload, and a record it refuses is untrusted even where Pick refused
// it as not additive. A release whose payload binds no migration keeps the record's own,
// which a tamper can drop: that is the named limit of a release signed without the keys.
func boundMigrations(record agentimage.Record) error {
	for i, release := range record.Releases {
		var signed struct {
			Optional map[string]string `json:"optional"`
		}
		_ = json.Unmarshal(release.Payload, &signed)
		breaking, bindsBreaking := signed.Optional[MigrationBreakingKey]
		level, bindsLevel := signed.Optional[MigrationLevelKey]
		held := release.Migration
		if held == nil {
			held = &agentimage.Migration{}
		}
		if (bindsBreaking && breaking != strconv.FormatBool(held.Breaking)) ||
			(bindsLevel && (release.Migration == nil || level != strconv.Itoa(held.Level))) {
			return fmt.Errorf("%w: release %d", errMigrationUnbound, i)
		}
	}
	return nil
}
