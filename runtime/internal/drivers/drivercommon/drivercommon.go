// Package drivercommon holds what the AWS, Azure, Google Cloud and DigitalOcean drivers share, so it lives once: the
// capped, jittered backoff of their HTTP clients, an environment's name and tags, the checks a scaling, an environment
// id and a removal while runs pin a version make, and the cadence of a repeating wake.
package drivercommon

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"math/rand/v2"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

// The tags the AWS and Azure drivers mark every resource of an environment with, and the value of the managed tag.
const (
	TagManaged     = "baori:managed"
	TagEnvironment = "baori:environment"
	TagCompany     = "baori:company"
	ManagedValue   = "true"
)

const (
	envPrefix     = "baori-"
	hashLength    = 8
	zoneUTC       = "UTC"
	minutesInHour = 60
	hoursInDay    = 24
)

var slugDrop = regexp.MustCompile(`[^a-z0-9]+`)

// Backoff is a retry policy: Attempts in all, waiting Base doubled each time up to Ceiling, each wait drawn by Jitter.
type Backoff struct {
	Attempts int
	Base     time.Duration
	Ceiling  time.Duration
	// Jitter draws the wait from the capped exponential; nil is full jitter, a uniform draw from zero to the cap.
	Jitter func(capped time.Duration) time.Duration
}

// Filled gives the policy with each field that is not set taken from defaults, and full jitter when no jitter is set.
func (b Backoff) Filled(defaults Backoff) Backoff {
	if b.Attempts <= 0 {
		b.Attempts = defaults.Attempts
	}
	if b.Base <= 0 {
		b.Base = defaults.Base
	}
	if b.Ceiling <= 0 {
		b.Ceiling = defaults.Ceiling
	}
	if b.Jitter == nil {
		b.Jitter = Full
	}
	return b
}

// Capped is the cap of the wait after the attempt of a filled policy: Base doubled for each attempt before it, at
// most Ceiling.
func (b Backoff) Capped(attempt int) time.Duration {
	wait := b.Base
	for range attempt - 1 {
		if wait >= b.Ceiling {
			break
		}
		wait *= 2
	}
	return min(wait, b.Ceiling)
}

// Full is full jitter: a uniform draw from zero to the cap.
func Full(capped time.Duration) time.Duration {
	return rand.N(capped + 1) //nolint:gosec // backoff jitter needs no secure randomness
}

// HTTPClient is the client given, or one with the timeout when none is.
func HTTPClient(given *http.Client, timeout time.Duration) *http.Client {
	if given == nil {
		return &http.Client{Timeout: timeout}
	}
	return given
}

// Now reads the clock, or the system clock when none is given.
func Now(clock scheduler.Clock) time.Time {
	if clock == nil {
		return scheduler.SystemClock{}.Now()
	}
	return clock.Now()
}

// Slug is text in lower case with each run of other characters a dash, cut to limit characters.
func Slug(text string, limit int) string {
	cleaned := strings.Trim(slugDrop.ReplaceAllString(strings.ToLower(text), "-"), "-")
	return strings.TrimRight(cleaned[:min(len(cleaned), limit)], "-")
}

// digestOf is the short digest an environment's id ends with: of its location, company and name, each its own part, and
// of its application as one more part when it is named, so every id made without one stays what it was.
func digestOf(location drivers.LocationRef, environment drivers.Environment) string {
	parts := []string{location.ID, environment.Company, environment.Name}
	if environment.Application != "" {
		parts = append(parts, environment.Application)
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])[:hashLength]
}

// ShortEnvironmentID is EnvironmentID for a cloud with short names: a company or name with nothing left once it is cut
// takes no place in the id.
func ShortEnvironmentID(location drivers.LocationRef, environment drivers.Environment, slugLimit int) string {
	id := envPrefix
	for _, part := range []string{Slug(environment.Company, slugLimit), Slug(environment.Name, slugLimit)} {
		if part != "" {
			id += part + "-"
		}
	}
	return id + digestOf(location, environment)
}

// EnvironmentID is the name every resource of an environment is named from: baori, the company and environment
// names, each cut to slugLimit, and a digest of the location, company, name and any named application, so two
// environments never share one.
func EnvironmentID(location drivers.LocationRef, environment drivers.Environment, slugLimit int) string {
	return envPrefix + Slug(environment.Company, slugLimit) + "-" + Slug(environment.Name, slugLimit) + "-" +
		digestOf(location, environment)
}

// CheckID refuses, with errLocation, an environment id this driver did not attach: one not named from baori, or
// longer than limit.
func CheckID(id string, limit int, errLocation error) error {
	if !strings.HasPrefix(id, envPrefix) || len(id) > limit {
		return fmt.Errorf("%w: %q is not an environment this driver attached", errLocation, id)
	}
	return nil
}

// Tags are the environment's own tags with the managed and environment tags set, the company tag when it has one, and
// the owner and project tags when they are named.
func Tags(environment drivers.Environment, env string) map[string]string {
	tags := maps.Clone(environment.Tags)
	if tags == nil {
		tags = map[string]string{}
	}
	tags[TagManaged], tags[TagEnvironment] = ManagedValue, env
	if environment.Company != "" {
		tags[TagCompany] = environment.Company
	}
	maps.Copy(tags, OwnerTags(environment))
	return tags
}

// CheckScaling refuses, with errScaling, a scaling with a negative value or more reserved copies than lanes.
func CheckScaling(scaling drivers.Scaling, errScaling error) error {
	if scaling.Lanes < 0 || scaling.Reserved < 0 || scaling.MemoryMB < 0 ||
		(scaling.Lanes > 0 && scaling.Reserved > scaling.Lanes) {
		return fmt.Errorf("%w: lanes %d, reserved %d and memory %d MB must be zero or more, with no more reserved "+
			"than lanes", errScaling, scaling.Lanes, scaling.Reserved, scaling.MemoryMB)
	}
	return nil
}

// Unpinned refuses, with drivers.ErrPinned naming them, while a run still pins a version of the environment.
func Unpinned(
	ctx context.Context, pinned func(context.Context, drivers.EnvironmentRef) ([]string, error),
	environment drivers.EnvironmentRef,
) error {
	held, err := pinned(ctx, environment)
	if err != nil {
		return err
	}
	if len(held) > 0 {
		return fmt.Errorf("%w: %s", drivers.ErrPinned, strings.Join(held, ", "))
	}
	return nil
}

// Cadence is the cadence of a repeating wake: every N minutes under an hour, hourly, or daily at the first time. A
// wake with another cadence is refused with errWake.
func Cadence(wake drivers.Wake, errWake error) (entries.Schedule, error) {
	every := wake.Every
	switch {
	case every <= 0 || every%time.Minute != 0:
		return entries.Schedule{}, fmt.Errorf("%w: a repeating wake repeats every whole number of minutes", errWake)
	case every < time.Hour && minutesInHour%int(every/time.Minute) == 0:
		return entries.Schedule{Cadence: "everyMinutes", Every: int(every / time.Minute), Zone: zoneUTC}, nil
	case every == time.Hour:
		return entries.Schedule{Cadence: "hourly", Zone: zoneUTC}, nil
	case every == hoursInDay*time.Hour:
		hour, minute := wake.At.UTC().Hour(), wake.At.UTC().Minute()
		return entries.Schedule{Cadence: "daily", Hour: &hour, Minute: &minute, Zone: zoneUTC}, nil
	}
	return entries.Schedule{}, fmt.Errorf("%w: a repeating wake repeats every minute count dividing an hour, hourly "+
		"or daily, not every %v", errWake, every)
}

// Place reads, through placeOf, the location of an environment this driver attached, and refuses with errLocation
// an id it did not attach (CheckID).
func Place[P any](
	ref drivers.EnvironmentRef, placeOf func(drivers.LocationRef) (P, error), limit int, errLocation error,
) (P, error) {
	where, err := placeOf(ref.Location)
	if err != nil {
		return where, err
	}
	return where, CheckID(ref.ID, limit, errLocation)
}

// Checked is how a deploy starts: the image's signature is checked against the customer's key before any call, then
// the environment is read by the driver's own names. It gives those names and the reference by digest the cloud runs.
func Checked[N any](
	key cryptojob.PublicKey, image drivers.ImageRef, environment drivers.EnvironmentRef,
	namesOf func(drivers.EnvironmentRef) (N, error),
) (N, string, error) {
	var none N
	err := imagesig.CheckImage(key, image.Repository, image.Digest, image.Payload, image.Signature)
	if err != nil {
		return none, "", err
	}
	named, err := namesOf(environment)
	if err != nil {
		return none, "", err
	}
	return named, image.Repository + "@" + image.Digest, nil
}
