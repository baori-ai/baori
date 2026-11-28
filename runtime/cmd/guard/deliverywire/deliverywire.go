// Package deliverywire puts run output deliveries together for the guard: the start check of the declared addresses,
// the outbox store the engine writes runs through, and the keyed deliver- handler every wakes.Handler takes.
package deliverywire

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/delivery"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// NotArmed is the one line a guard logs when the project declares deliveries and no wake scheduler is armed: a guard
// on --wakes inside keeps its own time and has no one-time wakes, so no delivery attempt ever fires there.
const NotArmed = "deliveries are declared, but this guard arms no wakes (--wakes inside), so no run output is " +
	"delivered; run the guard with --wakes eventbridge to deliver, or poll GET /api/runs/<id>"

// Inputs is what the guard gives deliveries: its store, the scheduler it arms wakes with (nil under --wakes inside),
// the entries the declarations are read from at send time, a secret read by name, its clock and its log.
type Inputs struct {
	Store     store.Store
	Scheduler wakes.Scheduler
	Table     func() (*entries.Table, error)
	Secret    func(name string) string
	Now       func() time.Time
	Logger    *slog.Logger
}

// Wired is deliveries as the guard uses them: the store the engine writes runs through, the outbox when a scheduler
// is armed and the store given otherwise, and the keyed map a wakes.Handler takes, nil without a scheduler.
type Wired struct {
	Store store.Store
	Keyed map[string]func(ctx context.Context, name string) error
}

// Build refuses a declaration the guard will not start with (a reserved or shared secret name, or one not set), then
// wires the outbox over the store when a scheduler is armed. A refused declaration still gives the store as it is, so
// the caller can close what it opened before it returns the error. With deliveries declared and no scheduler it logs
// NotArmed once and leaves the store as it is, so a run never reads as pending a send that cannot come.
func Build(in Inputs) (Wired, error) {
	table, _ := in.Table()
	if err := delivery.Check(table, in.secrets); err != nil {
		return Wired{Store: in.Store}, fmt.Errorf("guard: %w", err)
	}
	if in.Scheduler == nil {
		if table != nil && len(table.Deliveries) > 0 && in.Logger != nil {
			in.Logger.Warn(NotArmed)
		}
		return Wired{Store: in.Store}, nil
	}
	wired := in.wire()
	return Wired{Store: wired.Store, Keyed: wired.Keyed}, nil
}

// Keyed is the keyed deliver- handler alone, for guard wake, whose start already ran Build; nil without a scheduler.
func Keyed(in Inputs) map[string]func(ctx context.Context, name string) error {
	if in.Scheduler == nil {
		return nil
	}
	return in.wire().Keyed
}

func (in Inputs) wire() delivery.Wired {
	return delivery.New(delivery.Options{
		Store: in.Store, Scheduler: in.Scheduler, Table: in.Table, Secrets: in.secrets, Fence: connections.Fence{},
		Now: in.Now, Logger: in.Logger,
	})
}

func (in Inputs) secrets(name string) (string, bool) {
	value := in.Secret(name)
	return value, value != ""
}
