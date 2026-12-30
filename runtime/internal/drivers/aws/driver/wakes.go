package driver

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/controls/gateevent"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/pins"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/rds"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/waking"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivercommon"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/eventbridge"
)

// ErrWake refuses a wake the driver cannot arm.
var ErrWake = fmt.Errorf("%w: the wake is refused", drivers.ErrNotSupported)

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
	return drivercommon.Cadence(wake, ErrWake)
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

// modifyCluster is the one right sleep.set needs that no other operation does.
const modifyCluster = "rds:ModifyDBCluster"

// guardAnswer is how long the driver waits for an environment's guard to do a control event. A paused run database
// takes about half a minute to resume, so the 30 seconds of an ordinary call would send the event again.
const guardAnswer = 55 * time.Second

// WakingOn has the driver keep what it asked to wake on a board that outlives it, and gives the driver.
func (d *Driver) WakingOn(board *waking.Board) *Driver {
	d.board = board
	return d
}

// guarded is the Lambda client a control event is sent with, which waits guardAnswer for its answer.
func (d *Driver) guarded(n names) *call.Client {
	patient := http.Client{Timeout: guardAnswer}
	if d.cfg.HTTP != nil {
		patient.Transport = d.cfg.HTTP.Transport
	}
	client := d.functions(n).Call
	client.HTTP = &patient
	return client
}

// SetSleep sets how the environment's run database rests, and nothing else: no warm copy, no cap. A grant without
// rds:ModifyDBCluster is a drivers.MissingRightError that names it.
func (d *Driver) SetSleep(ctx context.Context, environment drivers.EnvironmentRef, mode string) error {
	n, err := namesOf(environment)
	if err != nil {
		return err
	}
	err = rds.Client{Call: d.client(n.region, rds.Service, rds.Service)}.Rest(ctx, n.cluster(), mode)
	if call.Is(err, "AccessDenied", "AccessDeniedException") {
		return &drivers.MissingRightError{Right: modifyCluster, Err: err}
	}
	return err
}

// WakeDatabase has the environment's guard read its run database once, which resumes a paused one, and says whether it
// answered yet. Asks at once, or within a minute, share the one statement.
func (d *Driver) WakeDatabase(ctx context.Context, environment drivers.EnvironmentRef) (string, error) {
	n, err := namesOf(environment)
	if err != nil {
		return "", err
	}
	clock := cmp.Or[scheduler.Clock](d.cfg.Clock, scheduler.SystemClock{})
	guard, err := d.stopping(environment, drivers.Asked{Kind: gateevent.SignerEgret, At: clock.Now()})
	if err != nil {
		return "", err
	}
	guard.on.Call.Retry.Attempts = 1
	awake, err := d.board.Wake(ctx, clock, n.cluster(), func(ctx context.Context) error {
		_, err := guard.send(ctx, gateevent.WakeDatabase, nil, false)
		return err
	})
	if err != nil {
		return "", err
	}
	if !awake {
		return drivers.DatabaseWaking, nil
	}
	return drivers.DatabaseAwake, nil
}

// KeepRunFolders has the environment's own guard keep its run folders at least so many days after their run is
// resolved. Its daily sweep is the only thing that deletes one: no rule is set on the bucket and nothing goes here.
func (d *Driver) KeepRunFolders(
	ctx context.Context, environment drivers.EnvironmentRef, days int, asked drivers.Asked,
) (drivers.FolderDays, error) {
	if days < gateevent.LeastDays || days > gateevent.MostDays {
		return drivers.FolderDays{}, drivers.ErrFolderDays
	}
	s, err := d.stopping(environment, asked)
	if err != nil {
		return drivers.FolderDays{}, err
	}
	event := s.event(gateevent.SetFolders)
	event.Days = days
	answer, err := s.tell(ctx, event)
	switch {
	case err != nil:
		return drivers.FolderDays{}, err
	case answer.Days != days:
		return drivers.FolderDays{}, drivers.ErrShorter
	}
	return drivers.FolderDays{Set: days, InForce: answer.DaysInForce, Already: answer.Already}, nil
}

// ChoosePins has the environment's own guard keep the waiting runs of one release or cancel them. It changes nothing in
// AWS: the versions stay whatever is chosen.
func (d *Driver) ChoosePins(
	ctx context.Context, environment drivers.EnvironmentRef, choice drivers.PinChoice, asked drivers.Asked,
) (drivers.PinsChosen, error) {
	s, err := d.stopping(environment, asked)
	if err != nil {
		return drivers.PinsChosen{}, err
	}
	event := s.event(gateevent.ChoosePins)
	if event.Release, event.Choice = choice.Release, gateevent.Keep; choice.Cancel {
		event.Choice = gateevent.Cancel
	}
	answer, err := s.tell(ctx, event)
	if err != nil {
		return drivers.PinsChosen{}, err
	}
	if answer.Full {
		held, err := d.cfg.Pinned(ctx, environment)
		return drivers.PinsChosen{}, errors.Join(err, pins.Full(held))
	}
	return drivers.PinsChosen{Already: answer.Already, Ended: answer.Ended, Stays: answer.Stays, More: answer.More}, nil
}

// PullRelease has the environment's own guard mark a release as pulled. With nothing live there is no guard to tell and
// no run that waits.
func (d *Driver) PullRelease(
	ctx context.Context, environment drivers.EnvironmentRef, digest string, asked drivers.Asked,
) error {
	s, err := d.stopping(environment, asked)
	if err != nil {
		return err
	}
	if live, err := s.on.Pointed(ctx, s.name); err != nil || live == "" {
		return err
	}
	event := s.event(gateevent.PullRelease)
	event.Release = digest
	_, err = s.tell(ctx, event)
	return err
}
