package gcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/jobrun"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

const (
	tickDeadline  = "30s"
	describedAs   = "baori:"
	descLimit     = 500
	minutesInHour = 60
	hoursInDay    = 24
	zoneUTC       = "UTC"
)

// ErrWake refuses a wake the driver cannot hold.
var ErrWake = fmt.Errorf("%w: the wake is refused", drivers.ErrNotSupported)

// ErrNoHeld says wakes are held in the run database and no held-wakes scheduler was given to the driver.
var ErrNoHeld = fmt.Errorf("%w: wakes are held in the run database, and this driver was given no held-wakes "+
	"scheduler", drivers.ErrNotSupported)

// ErrTags refuses tags too long to keep in a Cloud Scheduler job, which has no labels of its own.
var ErrTags = errors.New("the tags are too long to keep in a Cloud Scheduler description; use fewer or shorter tags")

func describe(labels map[string]string) (string, error) {
	written, err := json.Marshal(labels)
	if err != nil || len(describedAs)+len(written) > descLimit {
		return "", ErrTags
	}
	return describedAs + string(written), nil
}

func (d *Driver) tickBody(a attached) (doc, error) {
	described, err := describe(a.tags)
	if err != nil {
		return nil, err
	}
	target := hostRun + "/v2/" + a.job(jobrun.KindDue) + ":run"
	return doc{
		keyName: a.tick(), "description": described, "schedule": jobrun.DueCadence, "timeZone": zoneUTC,
		"attemptDeadline": tickDeadline,
		"httpTarget": doc{
			"uri": target, "httpMethod": http.MethodPost, "headers": doc{"Content-Type": "application/json"},
			"body":       base64.StdEncoding.EncodeToString([]byte("{}")),
			"oauthToken": doc{"serviceAccountEmail": a.account, "scope": scopeCloud},
		},
	}, nil
}

func (d *Driver) ensureTick(ctx context.Context, a attached) error {
	body, err := d.tickBody(a)
	if err != nil {
		return err
	}
	request := rest.Request{Method: http.MethodPost, Path: "/v1/" + a.parent() + "/jobs", JSON: body}
	_, err = d.client(hostScheduler).Do(ctx, request)
	if rest.IsStatus(err, http.StatusConflict) {
		return nil
	}
	return err
}

func (d *Driver) tickAction(ctx context.Context, n names, action string) error {
	request := rest.Request{Method: http.MethodPost, Path: "/v1/" + n.tick() + ":" + action, JSON: doc{}}
	_, err := d.client(hostScheduler).Do(ctx, request)
	return err
}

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

func armed(wake drivers.Wake) wakes.Wake {
	out := wakes.Wake{Kind: wakes.KindSweep, Name: wake.ID, At: wake.At}
	if strings.HasPrefix(wake.ID, wakes.RoutePrefix) {
		out.Kind = wakes.KindRoute
	}
	return out
}

// Schedule holds the wake in the run database; the one repeating Cloud Scheduler job ticks the held wakes each
// minute, so a wake fires at most a minute late and no Cloud Tasks queue or 30 day limit is involved.
func (d *Driver) Schedule(ctx context.Context, _ drivers.EnvironmentRef, wake drivers.Wake) error {
	if d.cfg.Held == nil {
		return ErrNoHeld
	}
	switch wake.Kind {
	case drivers.WakeOnce:
		return d.cfg.Held.Once(ctx, armed(wake))
	case drivers.WakeEvery:
		cadence, err := cadenceOf(wake)
		if err != nil {
			return err
		}
		return d.cfg.Held.Repeat(ctx, armed(wake), cadence)
	}
	return fmt.Errorf("%w: its kind is once or every, found %q", ErrWake, wake.Kind)
}

// Unschedule cancels the held wake by its name; one not held counts as cancelled.
func (d *Driver) Unschedule(ctx context.Context, _ drivers.EnvironmentRef, wakeID string) error {
	if d.cfg.Held == nil {
		return ErrNoHeld
	}
	return d.cfg.Held.Cancel(ctx, wakes.Wake{Name: wakeID})
}
