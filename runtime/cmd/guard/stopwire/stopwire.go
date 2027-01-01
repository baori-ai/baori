// Package stopwire gives a guard on Lambda the second half of its emergency stop: the cap on its own function's running
// copies, moved with the two rights its role has on that one function, and noted in the guard's own store.
package stopwire

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/cmd/guard/keyedwire"
	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/controls/capacity"
	"github.com/baori-ai/baori/runtime/internal/controls/command"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambda"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/stoptable"
)

// Parts is a SQL store that gives the parts a table of its own is built on.
type Parts interface {
	TableParts() (*sql.DB, func(context.Context, bool, func(*sql.Tx) error) error, func(string) string)
}

// Function is what names the function the guard runs in: its environment, the setting of its region and its clock.
type Function struct {
	Env       func(string) string
	RegionKey string
	Clock     scheduler.Clock
}

// Cap wires the cap into the controls. A guard that is no Lambda function, or keeps no SQL store, has none.
func Cap(service *controls.Service, parts Parts, on Function, runs command.Runs) {
	name := on.Env(keyedwire.FunctionNameKey)
	if name == "" || parts == nil {
		return
	}
	db, _, q := parts.TableParts()
	service.Cap(&capacity.Stop{
		Notes: stoptable.New(db, q),
		Lanes: lanes{name: name, client: lambda.Client{Call: &call.Client{
			Settings: aws.From(on.Env, on.Env(on.RegionKey)), Host: lambda.Service, Service: lambda.Service,
			Credentials: on.Env, Clock: on.Clock,
		}}},
		Running: func() (int, error) { return command.Running(runs) },
	})
}

type lanes struct {
	name   string
	client lambda.Client
}

// Set caps the function's running copies.
func (l lanes) Set(ctx context.Context, count int) error {
	return answered(l.client.Lanes(ctx, l.name, count))
}

// Clear removes the cap.
func (l lanes) Clear(ctx context.Context) error { return answered(l.client.ClearLanes(ctx, l.name)) }

// answered marks a refusal AWS gave for good. A broken connection, a server error and a throttled call are not one: a
// try before the last may have changed the cap.
func answered(err error) error {
	var refused *call.Error
	if errors.As(err, &refused) && !call.Retried(err) {
		return fmt.Errorf("%w: %w", capacity.ErrRefused, err)
	}
	return err
}
