package drivercommon_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivercommon"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

var errRefused = errors.New("refused")

const (
	company = "Acme"
	envID   = "baori-a"
)

type fixedClock struct{ at time.Time }

func (c fixedClock) Now() time.Time { return c.at }

func (fixedClock) Sleep(context.Context, time.Duration) error { return nil }

func TestAnUnsetBackoffTakesTheDefaultsAndFullJitterDrawsUnderTheCap(t *testing.T) {
	defaults := drivercommon.Backoff{Attempts: 3, Base: time.Second, Ceiling: 4 * time.Second}
	filled := drivercommon.Backoff{}.Filled(defaults)
	if filled.Attempts != 3 || filled.Base != time.Second || filled.Ceiling != 4*time.Second || filled.Jitter == nil {
		t.Fatalf("got %+v, want the defaults", filled)
	}
	caps := map[int]time.Duration{1: time.Second, 2: 2 * time.Second, 3: 4 * time.Second, 9: 4 * time.Second}
	for attempt, want := range caps {
		if got := filled.Capped(attempt); got != want {
			t.Errorf("attempt %d is capped at %v, want %v", attempt, got, want)
		}
	}
}

func TestFullJitterDrawsUnderTheCapAndASetBackoffKeepsItsOwn(t *testing.T) {
	filled := drivercommon.Backoff{}.Filled(drivercommon.Backoff{})
	for range 50 {
		if got := filled.Jitter(time.Second); got < 0 || got > time.Second {
			t.Fatalf("drew %v, want 0 to 1s", got)
		}
	}
	set := drivercommon.Backoff{Attempts: 1, Base: 1, Ceiling: 2, Jitter: drivercommon.Full}
	own := set.Filled(drivercommon.Backoff{})
	if own.Attempts != 1 || own.Base != 1 || own.Ceiling != 2 {
		t.Errorf("a set backoff changed to %+v", own)
	}
}

func TestTheHTTPClientAndTheClockFallBackOnlyWhenNoneIsGiven(t *testing.T) {
	given := &http.Client{}
	if drivercommon.HTTPClient(given, time.Second) != given {
		t.Error("the given client was replaced")
	}
	if made := drivercommon.HTTPClient(nil, time.Second); made.Timeout != time.Second {
		t.Errorf("the made client times out after %v", made.Timeout)
	}
	at := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	if got := drivercommon.Now(fixedClock{at: at}); !got.Equal(at) {
		t.Errorf("the clock read %v", got)
	}
	if drivercommon.Now(nil).IsZero() {
		t.Error("the system clock read zero")
	}
}

func TestAnEnvironmentIsNamedFromItsCompanyNameAndADigestAndOnlyThoseIdsAreTaken(t *testing.T) {
	if got := drivercommon.Slug("  Acme & Sons Holding  ", 12); got != "acme-sons-ho" {
		t.Errorf("the slug is %q", got)
	}
	environment := drivers.Environment{Company: company, Name: "Prod"}
	id := drivercommon.EnvironmentID(drivers.LocationRef{ID: hereID}, environment, 12)
	if !strings.HasPrefix(id, "baori-acme-prod-") || len(id) != len("baori-acme-prod-")+8 {
		t.Errorf("the id is %q", id)
	}
	if err := drivercommon.CheckID(id, 48, errRefused); err != nil {
		t.Errorf("an id this driver made was refused: %v", err)
	}
	for _, bad := range []string{"acme-prod", id + strings.Repeat("x", 48)} {
		if err := drivercommon.CheckID(bad, 48, errRefused); !errors.Is(err, errRefused) {
			t.Errorf("the id %q gave %v", bad, err)
		}
	}
}

func TestTheEnvironmentsPlaceIsReadOnlyForAnIdThisDriverAttached(t *testing.T) {
	placeOf := func(location drivers.LocationRef) (string, error) {
		if location.ID == "" {
			return "", errRefused
		}
		return location.ID, nil
	}
	ref := drivers.EnvironmentRef{ID: envID, Location: drivers.LocationRef{ID: "eu"}}
	where, err := drivercommon.Place(ref, placeOf, 48, errRefused)
	if err != nil || where != "eu" {
		t.Errorf("got %q, %v", where, err)
	}
	ref.Location = drivers.LocationRef{}
	if _, err := drivercommon.Place(ref, placeOf, 48, errRefused); !errors.Is(err, errRefused) {
		t.Errorf("no location gave %v", err)
	}
}

func TestTagsKeepTheEnvironmentsOwnAndMarkItManaged(t *testing.T) {
	bare := drivercommon.Tags(drivers.Environment{}, envID)
	if bare[drivercommon.TagManaged] != drivercommon.ManagedValue || bare[drivercommon.TagEnvironment] != envID {
		t.Errorf("got %v", bare)
	}
	if _, found := bare[drivercommon.TagCompany]; found {
		t.Errorf("no company gave the company tag: %v", bare)
	}
	own := map[string]string{"team": "ops"}
	tags := drivercommon.Tags(drivers.Environment{Company: company, Tags: own}, envID)
	if tags["team"] != "ops" || tags[drivercommon.TagCompany] != company || len(own) != 1 {
		t.Errorf("got %v, and the environment's own tags became %v", tags, own)
	}
}

func TestAScalingOutOfRangeIsRefused(t *testing.T) {
	if err := drivercommon.CheckScaling(drivers.Scaling{Lanes: 2, Reserved: 1}, errRefused); err != nil {
		t.Errorf("a fair scaling gave %v", err)
	}
	for _, bad := range []drivers.Scaling{{Lanes: -1}, {Reserved: -1}, {MemoryMB: -1}, {Lanes: 1, Reserved: 2}} {
		if err := drivercommon.CheckScaling(bad, errRefused); !errors.Is(err, errRefused) {
			t.Errorf("%+v gave %v", bad, err)
		}
	}
}

func TestARemovalWaitsWhileARunPinsAVersion(t *testing.T) {
	ref := drivers.EnvironmentRef{ID: envID}
	none := func(context.Context, drivers.EnvironmentRef) ([]string, error) { return nil, nil }
	held := func(context.Context, drivers.EnvironmentRef) ([]string, error) { return []string{"run_1"}, nil }
	broken := func(context.Context, drivers.EnvironmentRef) ([]string, error) { return nil, errRefused }
	if err := drivercommon.Unpinned(t.Context(), none, ref); err != nil {
		t.Errorf("no pin gave %v", err)
	}
	err := drivercommon.Unpinned(t.Context(), held, ref)
	if !errors.Is(err, drivers.ErrPinned) || !strings.Contains(err.Error(), "run_1") {
		t.Errorf("a pin gave %v", err)
	}
	if err := drivercommon.Unpinned(t.Context(), broken, ref); !errors.Is(err, errRefused) {
		t.Errorf("an unread pin gave %v", err)
	}
}

func TestARepeatingWakeIsEveryFewMinutesHourlyOrDaily(t *testing.T) {
	at := time.Date(2026, 11, 28, 9, 30, 0, 0, time.UTC)
	cadences := map[time.Duration]string{15 * time.Minute: "everyMinutes", time.Hour: "hourly", 24 * time.Hour: "daily"}
	for every, want := range cadences {
		got, err := drivercommon.Cadence(drivers.Wake{Every: every, At: at}, errRefused)
		if err != nil || got.Cadence != want || got.Zone != "UTC" {
			t.Errorf("every %v gave %+v, %v", every, got, err)
		}
	}
	for _, bad := range []time.Duration{0, time.Second, 7 * time.Minute, 2 * time.Hour} {
		if _, err := drivercommon.Cadence(drivers.Wake{Every: bad}, errRefused); !errors.Is(err, errRefused) {
			t.Errorf("every %v gave %v", bad, err)
		}
	}
}

func TestADeployStartsOnlyWithTheCustomersSignatureAndAnEnvironmentTheDriverNames(t *testing.T) {
	customer, other := drivertest.NewSigner(t), drivertest.NewSigner(t)
	digest := drivertest.Digest(1)
	image := customer.Image(t, "registry.example.com/shop", digest)
	named := func(ref drivers.EnvironmentRef) (string, error) { return "named " + ref.ID, nil }
	environment := drivers.EnvironmentRef{ID: envID}
	names, reference, err := drivercommon.Checked(customer.Public(), image, environment, named)
	if err != nil || names != "named "+envID || reference != "registry.example.com/shop@"+digest {
		t.Fatalf("got %q %q %v", names, reference, err)
	}
	unread := func(drivers.EnvironmentRef) (string, error) {
		t.Error("the environment was read before the signature was checked")
		return "", nil
	}
	if _, reference, err = drivercommon.Checked(other.Public(), image, environment, unread); reference != "" ||
		!errors.Is(err, imagesig.ErrWrongKey) {
		t.Errorf("another key gave %q %v", reference, err)
	}
	refuse := func(drivers.EnvironmentRef) (string, error) { return "half", errRefused }
	names, reference, err = drivercommon.Checked(customer.Public(), image, environment, refuse)
	if names != "" || reference != "" || !errors.Is(err, errRefused) {
		t.Errorf("an environment of nobody gave %q %q %v", names, reference, err)
	}
}
