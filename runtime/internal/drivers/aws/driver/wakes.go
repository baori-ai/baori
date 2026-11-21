package driver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/eventbridge"
)

// ErrWake refuses a wake the driver cannot arm.
var ErrWake = fmt.Errorf("%w: the wake is refused", drivers.ErrNotSupported)

const (
	zoneUTC       = "UTC"
	minutesInHour = 60
	hoursInDay    = 24
)

// ScheduleName is the one name a wake is armed under, made from its id alone so Unschedule finds it: the id itself
// when it fits a schedule name, as every id the wakes package makes from a run or an approval does, or a digest of it.
// Arming the same wake twice updates its one schedule.
func ScheduleName(wakeID string) string {
	if fits(wakeID) {
		return wakeID
	}
	sum := sha256.Sum256([]byte(wakeID))
	return "wake-" + hex.EncodeToString(sum[:])[:24]
}

func fits(name string) bool {
	return len(name) > 0 && len(name) <= wakes.NameLimit && nameShape().MatchString(name)
}

func nameShape() *regexp.Regexp { return regexp.MustCompile(`^[0-9A-Za-z._-]+$`) }

func (d *Driver) scheduler(n names) (*eventbridge.Client, error) {
	seam := aws.From(d.cfg.Env, n.region)
	if err := seam.Guard(); err != nil {
		return nil, err
	}
	return eventbridge.New(eventbridge.Settings{
		Region: n.region, Endpoint: seam.Endpoint, Group: n.group(),
		TargetARN: n.liveARN(), RoleARN: n.roleARN(RoleScheduler), Env: d.credentials, Client: d.cfg.HTTP,
		Clock: d.cfg.Clock,
	})
}

// cadenceOf is the cadence of a repeating wake: every N minutes under an hour, hourly, or daily at the first time.
func cadenceOf(wake drivers.Wake) (entries.Schedule, error) {
	every := wake.Every
	switch {
	case every <= 0 || every%time.Minute != 0:
		return entries.Schedule{}, fmt.Errorf("%w: a repeating wake repeats every whole number of minutes", ErrWake)
	case every < time.Hour && minutesInHour%int(every/time.Minute) == 0:
		return entries.Schedule{Cadence: "everyMinutes", Every: int(every / time.Minute), Zone: zoneUTC}, nil
	case every == time.Hour:
		return entries.Schedule{Cadence: "hourly", Zone: zoneUTC}, nil
	case every == hoursInDay*time.Hour:
		hour, minute := wake.At.UTC().Hour(), wake.At.UTC().Minute()
		return entries.Schedule{Cadence: "daily", Hour: &hour, Minute: &minute, Zone: zoneUTC}, nil
	}
	return entries.Schedule{}, fmt.Errorf("%w: a repeating wake repeats every minute count dividing an hour, hourly "+
		"or daily, not every %v", ErrWake, every)
}

// Schedule arms the wake in the environment's schedule group, to invoke the live alias even while no copy runs: a
// one-time wake deletes itself after it fires and settles the store when it does, so a late one finds nothing left
// to do; a repeating wake whose name is a route's fires that route.
func (d *Driver) Schedule(ctx context.Context, environment drivers.EnvironmentRef, wake drivers.Wake) error {
	n, err := namesOf(environment)
	if err != nil {
		return err
	}
	client, err := d.scheduler(n)
	if err != nil {
		return err
	}
	armed := wakes.Wake{Kind: wakes.KindSweep, Name: ScheduleName(wake.ID), At: wake.At}
	if strings.HasPrefix(armed.Name, wakes.RoutePrefix) {
		armed.Kind = wakes.KindRoute
	}
	switch wake.Kind {
	case drivers.WakeOnce:
		return client.Once(ctx, armed)
	case drivers.WakeEvery:
		cadence, err := cadenceOf(wake)
		if err != nil {
			return err
		}
		return client.Repeat(ctx, armed, cadence)
	}
	return fmt.Errorf("%w: its kind is once or every, found %q", ErrWake, wake.Kind)
}

// Unschedule deletes the wake's schedule; one already gone counts as deleted.
func (d *Driver) Unschedule(ctx context.Context, environment drivers.EnvironmentRef, wakeID string) error {
	n, err := namesOf(environment)
	if err != nil {
		return err
	}
	client, err := d.scheduler(n)
	if err != nil {
		return err
	}
	return client.Cancel(ctx, wakes.Wake{Name: ScheduleName(wakeID)})
}
