package driver

import (
	"cmp"
	"context"
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/controls/gateevent"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/rds"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/waking"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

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
